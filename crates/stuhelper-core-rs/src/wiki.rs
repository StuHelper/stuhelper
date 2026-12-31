//! Wiki Flat-AST structural validation and semantic block / heading indexing (`SHWK` -> `SHWI` v1).

use alloc::vec::Vec;
use core::mem::MaybeUninit;

use crate::cancel::ShCancelToken;
use crate::error::ShErrorCode;

pub const WIKI_MAX_INPUT_BYTES: usize = 4 * 1024 * 1024;
pub const WIKI_MAX_OUTPUT_BYTES: usize = 4 * 1024 * 1024;
pub const WIKI_MAX_NODES: usize = 20_000;
pub const WIKI_MAX_DEPTH: u16 = 64;
pub const WIKI_MAX_SPARSE_TABLE_CELLS: usize = 20_000;

pub const SHWK_MAGIC: [u8; 4] = *b"SHWK";
pub const SHWI_MAGIC: [u8; 4] = *b"SHWI";
pub const SHWK_VERSION: u16 = 1;

/// SHWI borrows anchors from SHWK while writing. The two destinations and
/// the input must be disjoint before either ABI writes through a host pointer.
pub fn buffers_overlap(input: usize, len: usize, output: usize, cap: usize, length: usize) -> bool {
    let overlaps =
        |a: usize, n: usize, b: usize, m: usize| a < b.saturating_add(m) && b < a.saturating_add(n);
    overlaps(input, len, length, 4)
        || (cap != 0
            && output != 0
            && (overlaps(input, len, output, cap) || overlaps(output, cap, length, 4)))
}

pub const NODE_DOCUMENT: u8 = 0;
pub const NODE_HEADING: u8 = 1;
pub const NODE_PARAGRAPH: u8 = 2;
pub const NODE_BLOCKQUOTE: u8 = 3;
pub const NODE_LIST: u8 = 4;
pub const NODE_LIST_ITEM: u8 = 5;
pub const NODE_CODE_BLOCK: u8 = 6;
pub const NODE_RULE: u8 = 7;
pub const NODE_TABLE: u8 = 8;
pub const NODE_TABLE_HEADER: u8 = 9;
pub const NODE_TABLE_ROW: u8 = 10;
pub const NODE_TABLE_CELL: u8 = 11;

struct ParsedNode<'a> {
    parent_index: i32,
    kind: u8,
    level: u8,
    anchor: &'a [u8],
}

#[derive(Clone, Copy)]
pub struct WikiBlockSlice {
    pub root_node_index: u32,
    pub end_node_index: u32,
    pub kind: u8,
    pub level: u8,
    pub flags: u16,
}

#[derive(Clone, Copy)]
pub struct WikiHeadingEntry<'a> {
    pub node_index: u32,
    pub block_index: u32,
    pub level: u8,
    pub anchor: &'a [u8],
}

pub struct WikiIndexResult<'a> {
    pub max_depth: u16,
    pub blocks: Vec<WikiBlockSlice>,
    pub headings: Vec<WikiHeadingEntry<'a>>,
}

#[inline]
fn read_u16_le(buf: &[u8], off: usize) -> Option<u16> {
    if off + 2 > buf.len() {
        return None;
    }
    Some(u16::from_le_bytes([buf[off], buf[off + 1]]))
}

#[inline]
fn read_u32_le(buf: &[u8], off: usize) -> Option<u32> {
    if off + 4 > buf.len() {
        return None;
    }
    Some(u32::from_le_bytes([
        buf[off],
        buf[off + 1],
        buf[off + 2],
        buf[off + 3],
    ]))
}

#[inline]
fn read_i32_le(buf: &[u8], off: usize) -> Option<i32> {
    read_u32_le(buf, off).map(|v| v as i32)
}

// A bounded WASM instance can still be short of workspace when the host owns
// a large input/output pair. Never call the aborting allocator on that path.
fn reserved<T>(count: usize) -> Result<Vec<T>, ShErrorCode> {
    let mut values = Vec::new();
    values
        .try_reserve_exact(count)
        .map_err(|_| ShErrorCode::LimitExceeded)?;
    Ok(values)
}

fn filled(count: usize, value: u32) -> Result<Vec<u32>, ShErrorCode> {
    let mut values = reserved(count)?;
    values.resize(count, value);
    Ok(values)
}

/// Validated metadata. Anchors borrow the input until the final SHWI write.
pub struct WikiIndexPlan<'a> {
    nodes: Vec<ParsedNode<'a>>,
    max_depth: u16,
    block_count: usize,
    heading_count: usize,
    anchor_bytes: usize,
}

/// Validate once and count the wire records without allocating an output index.
pub fn prepare_wiki_index<'a>(
    input: &'a [u8],
    cancel: Option<&ShCancelToken>,
) -> Result<WikiIndexPlan<'a>, ShErrorCode> {
    if input.len() > WIKI_MAX_INPUT_BYTES {
        return Err(ShErrorCode::LimitExceeded);
    }
    if input.len() < 12 {
        return Err(ShErrorCode::InvalidStructure);
    }
    if input[0..4] != SHWK_MAGIC {
        return Err(ShErrorCode::InvalidStructure);
    }
    let version = read_u16_le(input, 4).ok_or(ShErrorCode::InvalidStructure)?;
    if version != SHWK_VERSION {
        return Err(ShErrorCode::AbiMismatch);
    }
    let node_count = read_u32_le(input, 8).ok_or(ShErrorCode::InvalidStructure)? as usize;
    if node_count == 0 {
        return Err(ShErrorCode::InvalidStructure);
    }
    if node_count > WIKI_MAX_NODES {
        return Err(ShErrorCode::LimitExceeded);
    }

    let mut nodes: Vec<ParsedNode<'a>> = reserved(node_count)?;
    let mut ancestors = [0i32; WIKI_MAX_DEPTH as usize + 1];
    let mut depth = 0usize;
    let mut max_depth: u16 = 0;
    let (mut block_count, mut heading_count) = (0, 0);
    let mut anchor_bytes = 0;

    let mut cursor: usize = 12;
    for i in 0..node_count {
        if (i & 0xff) == 0 && cancel.is_some_and(ShCancelToken::is_cancelled) {
            return Err(ShErrorCode::Cancelled);
        }
        if cursor + 12 > input.len() {
            return Err(ShErrorCode::InvalidStructure);
        }
        let index = read_u32_le(input, cursor).ok_or(ShErrorCode::InvalidStructure)?;
        let parent_index = read_i32_le(input, cursor + 4).ok_or(ShErrorCode::InvalidStructure)?;
        let kind = input[cursor + 8];
        let level = input[cursor + 9];
        let anchor_len =
            read_u16_le(input, cursor + 10).ok_or(ShErrorCode::InvalidStructure)? as usize;
        cursor += 12;

        if cursor + anchor_len > input.len() {
            return Err(ShErrorCode::InvalidStructure);
        }
        let anchor = &input[cursor..cursor + anchor_len];
        cursor += anchor_len;

        if index as usize != i || core::str::from_utf8(anchor).is_err() {
            return Err(ShErrorCode::InvalidStructure);
        }
        if kind > 21 || (kind == NODE_DOCUMENT) != (i == 0) {
            return Err(ShErrorCode::InvalidStructure);
        }
        if i == 0 {
            if parent_index != -1 {
                return Err(ShErrorCode::InvalidStructure);
            }
        } else {
            // A preorder child may only point to an ancestor of the previous node.
            while depth > 0 && ancestors[depth] != parent_index {
                depth -= 1;
            }
            if ancestors[depth] != parent_index {
                return Err(ShErrorCode::InvalidStructure);
            }
            depth += 1;
            if depth > WIKI_MAX_DEPTH as usize {
                return Err(ShErrorCode::LimitExceeded);
            }
            ancestors[depth] = index as i32;
            max_depth = max_depth.max(depth as u16);
        }

        if parent_index == 0 {
            block_count += 1;
        }
        if kind == NODE_HEADING && !anchor.is_empty() {
            heading_count += 1;
            // Disjoint ranges of the bounded input.
            anchor_bytes += anchor.len();
        }
        nodes.push(ParsedNode {
            parent_index,
            kind,
            level,
            anchor,
        });
    }

    if cursor != input.len() {
        return Err(ShErrorCode::InvalidStructure);
    }

    // Validate parent-child nesting and count table cells in reverse order.
    let mut child_cell_counts: Vec<u32> = filled(node_count, 0)?;
    let mut row_counts: Vec<u32> = filled(node_count, 0)?;
    let mut max_cols: Vec<u32> = filled(node_count, 0)?;

    for i in (1..node_count).rev() {
        if (i & 0xff) == 0 && cancel.is_some_and(ShCancelToken::is_cancelled) {
            return Err(ShErrorCode::Cancelled);
        }
        let p = nodes[i].parent_index as usize;
        let parent_kind = nodes[p].kind;
        let child_kind = nodes[i].kind;

        if parent_kind == NODE_TABLE_HEADER || parent_kind == NODE_TABLE_ROW {
            if child_kind != NODE_TABLE_CELL {
                return Err(ShErrorCode::InvalidStructure);
            }
            child_cell_counts[p] = child_cell_counts[p].saturating_add(1);
        } else if parent_kind == NODE_TABLE
            && (child_kind == NODE_TABLE_HEADER || child_kind == NODE_TABLE_ROW)
        {
            row_counts[p] = row_counts[p].saturating_add(1);
            let cols = child_cell_counts[i];
            if cols > max_cols[p] {
                max_cols[p] = cols;
            }
        }
    }

    // Validate sparse table cell budget across all table nodes.
    for i in 0..node_count {
        if nodes[i].kind == NODE_TABLE {
            let rows = row_counts[i] as usize;
            let cols = max_cols[i] as usize;
            if rows.saturating_mul(cols) > WIKI_MAX_SPARSE_TABLE_CELLS {
                return Err(ShErrorCode::LimitExceeded);
            }
        }
    }

    Ok(WikiIndexPlan {
        nodes,
        max_depth,
        block_count,
        heading_count,
        anchor_bytes,
    })
}

impl<'a> WikiIndexPlan<'a> {
    // Preorder validation guarantees each top-level block ends at the next root.
    fn blocks(&self) -> impl Iterator<Item = WikiBlockSlice> + '_ {
        let mut roots = self
            .nodes
            .iter()
            .enumerate()
            .filter(|(_, n)| n.parent_index == 0)
            .peekable();
        core::iter::from_fn(move || {
            let (i, node) = roots.next()?;
            let end = roots.peek().map_or(self.nodes.len(), |(next, _)| *next);
            Some(WikiBlockSlice {
                root_node_index: i as u32,
                end_node_index: end as u32,
                kind: node.kind,
                level: if node.kind == NODE_HEADING {
                    node.level.clamp(1, 6)
                } else {
                    node.level
                },
                flags: 0,
            })
        })
    }

    fn headings(&self) -> impl Iterator<Item = WikiHeadingEntry<'a>> + '_ {
        let mut blocks_seen = 0;
        self.nodes.iter().enumerate().filter_map(move |(i, node)| {
            if node.parent_index == 0 {
                blocks_seen += 1;
            }
            if node.kind == NODE_HEADING && !node.anchor.is_empty() {
                Some(WikiHeadingEntry {
                    node_index: i as u32,
                    block_index: blocks_seen - 1,
                    level: node.level.clamp(1, 6),
                    anchor: node.anchor,
                })
            } else {
                None
            }
        })
    }

    pub fn encoded_len(&self) -> Result<usize, ShErrorCode> {
        encoded_len(self.block_count, self.heading_count, self.anchor_bytes)
    }

    /// Write directly into caller-owned storage. A short buffer is left untouched.
    pub fn write_into(&self, out: &mut [MaybeUninit<u8>]) -> Result<(), ShErrorCode> {
        let required = self.encoded_len()?;
        if out.len() < required {
            return Err(ShErrorCode::BufferTooSmall);
        }
        let mut cursor = 0;
        write_index(
            |bytes| {
                let end = cursor + bytes.len();
                out[cursor..end].write_copy_of_slice(bytes);
                cursor = end;
            },
            self.max_depth,
            self.block_count,
            self.heading_count,
            self.blocks(),
            self.headings(),
        );
        debug_assert_eq!(cursor, required);
        Ok(())
    }
}

/// Materialize an owned index for Rust callers that need random access.
pub fn validate_and_index_wiki<'a>(
    input: &'a [u8],
    cancel: Option<&ShCancelToken>,
) -> Result<WikiIndexResult<'a>, ShErrorCode> {
    let plan = prepare_wiki_index(input, cancel)?;
    let mut blocks = reserved(plan.block_count)?;
    let mut headings = reserved(plan.heading_count)?;
    blocks.extend(plan.blocks());
    headings.extend(plan.headings());
    Ok(WikiIndexResult {
        max_depth: plan.max_depth,
        blocks,
        headings,
    })
}

fn encoded_len(blocks: usize, headings: usize, anchor_bytes: usize) -> Result<usize, ShErrorCode> {
    blocks
        .checked_add(headings)
        .and_then(|n| n.checked_mul(12))
        .and_then(|n| n.checked_add(16))
        .and_then(|n| n.checked_add(anchor_bytes))
        .filter(|&n| n <= WIKI_MAX_OUTPUT_BYTES)
        .ok_or(ShErrorCode::LimitExceeded)
}

fn write_index<'a>(
    mut put: impl FnMut(&[u8]),
    max_depth: u16,
    block_count: usize,
    heading_count: usize,
    blocks: impl Iterator<Item = WikiBlockSlice>,
    headings: impl Iterator<Item = WikiHeadingEntry<'a>>,
) {
    put(&SHWI_MAGIC);
    put(&SHWK_VERSION.to_le_bytes());
    put(&max_depth.to_le_bytes());
    put(&(block_count as u32).to_le_bytes());
    put(&(heading_count as u32).to_le_bytes());
    for b in blocks {
        put(&b.root_node_index.to_le_bytes());
        put(&b.end_node_index.to_le_bytes());
        put(&[b.kind, b.level]);
        put(&b.flags.to_le_bytes());
    }
    for h in headings {
        put(&h.node_index.to_le_bytes());
        put(&h.block_index.to_le_bytes());
        put(&[h.level, 0]);
        put(&(h.anchor.len() as u16).to_le_bytes());
        put(h.anchor);
    }
}

pub fn encode_wiki_index(result: &WikiIndexResult<'_>) -> Result<Vec<u8>, ShErrorCode> {
    let mut anchor_bytes = 0usize;
    for h in &result.headings {
        if h.anchor.len() > u16::MAX as usize {
            return Err(ShErrorCode::LimitExceeded);
        }
        anchor_bytes = anchor_bytes
            .checked_add(h.anchor.len())
            .ok_or(ShErrorCode::LimitExceeded)?;
    }
    let total = encoded_len(result.blocks.len(), result.headings.len(), anchor_bytes)?;
    let mut out = reserved(total)?;
    write_index(
        |bytes| out.extend_from_slice(bytes),
        result.max_depth,
        result.blocks.len(),
        result.headings.len(),
        result.blocks.iter().copied(),
        result.headings.iter().copied(),
    );
    Ok(out)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn push_u16_le(out: &mut Vec<u8>, v: u16) {
        out.extend_from_slice(&v.to_le_bytes());
    }

    fn push_u32_le(out: &mut Vec<u8>, v: u32) {
        out.extend_from_slice(&v.to_le_bytes());
    }

    fn encode_nodes(nodes: &[(u32, i32, u8, u8, &[u8])]) -> Vec<u8> {
        let mut out = Vec::new();
        out.extend_from_slice(&SHWK_MAGIC);
        push_u16_le(&mut out, SHWK_VERSION);
        push_u16_le(&mut out, 0);
        push_u32_le(&mut out, nodes.len() as u32);
        for &(idx, parent, kind, level, anchor) in nodes {
            push_u32_le(&mut out, idx);
            push_u32_le(&mut out, parent as u32);
            out.push(kind);
            out.push(level);
            push_u16_le(&mut out, anchor.len() as u16);
            out.extend_from_slice(anchor);
        }
        out
    }

    #[test]
    fn indexes_blocks_and_headings() {
        let input = encode_nodes(&[
            (0, -1, NODE_DOCUMENT, 0, b""),
            (1, 0, NODE_HEADING, 2, b"intro"),
            (2, 1, 12, 0, b""),
            (3, 0, NODE_PARAGRAPH, 0, b""),
            (4, 3, 12, 0, b""),
        ]);
        let res = validate_and_index_wiki(&input, None).expect("valid wiki");
        assert_eq!(res.max_depth, 2);
        assert_eq!(res.blocks.len(), 2);
        assert_eq!(res.blocks[0].root_node_index, 1);
        assert_eq!(res.blocks[0].end_node_index, 3);
        assert_eq!(res.blocks[1].root_node_index, 3);
        assert_eq!(res.blocks[1].end_node_index, 5);
        assert_eq!(res.headings.len(), 1);
        assert_eq!(res.headings[0].block_index, 0);
        assert_eq!(res.headings[0].anchor, b"intro");

        let encoded = encode_wiki_index(&res).expect("encode");
        assert_eq!(&encoded[0..4], &SHWI_MAGIC);
    }

    #[test]
    fn rejects_invalid_utf8_and_unrepresentable_output_before_writing() {
        let input = encode_nodes(&[
            (0, -1, NODE_DOCUMENT, 0, b""),
            (1, 0, NODE_HEADING, 1, b"\xed\xa0\x80"),
        ]);
        assert_eq!(
            prepare_wiki_index(&input, None).err(),
            Some(ShErrorCode::InvalidStructure)
        );

        // The extra SHWI heading records can push a legal SHWK past the output budget.
        let anchor = alloc::vec![b'a'; 65_515];
        let mut nodes = alloc::vec![(0, -1, NODE_DOCUMENT, 0, b"".as_slice())];
        for i in 1..=64 {
            nodes.push((i, 0, NODE_HEADING, 1, &anchor));
        }
        let input = encode_nodes(&nodes);
        assert!(input.len() < WIKI_MAX_INPUT_BYTES);
        let plan = prepare_wiki_index(&input, None).unwrap();
        assert_eq!(plan.encoded_len(), Err(ShErrorCode::LimitExceeded));
        assert_eq!(plan.write_into(&mut []), Err(ShErrorCode::LimitExceeded));
    }

    #[test]
    fn rejects_nested_document_and_closed_subtree() {
        for child in [
            (3, 2, NODE_DOCUMENT, 0, &b""[..]),
            (3, 1, NODE_PARAGRAPH, 0, &b""[..]),
        ] {
            let input = encode_nodes(&[
                (0, -1, NODE_DOCUMENT, 0, b""),
                (1, 0, NODE_BLOCKQUOTE, 0, b""),
                (2, 0, NODE_BLOCKQUOTE, 0, b""),
                child,
            ]);
            assert_eq!(
                validate_and_index_wiki(&input, None).err(),
                Some(ShErrorCode::InvalidStructure)
            );
        }
    }

    #[test]
    fn rejects_depth_over_64() {
        let mut nodes: Vec<(u32, i32, u8, u8, &[u8])> = Vec::new();
        nodes.push((0, -1, NODE_DOCUMENT, 0, b""));
        for i in 1..=65u32 {
            nodes.push((i, (i - 1) as i32, NODE_BLOCKQUOTE, 0, b""));
        }
        let input = encode_nodes(&nodes);
        assert_eq!(
            validate_and_index_wiki(&input, None).err(),
            Some(ShErrorCode::LimitExceeded)
        );
    }

    #[test]
    fn rejects_sparse_table_amplification() {
        // 1 header row with 201 cells + 100 empty rows => 101 * 201 = 20301 > 20000
        let mut nodes: Vec<(u32, i32, u8, u8, &[u8])> = Vec::new();
        nodes.push((0, -1, NODE_DOCUMENT, 0, b""));
        nodes.push((1, 0, NODE_TABLE, 0, b""));
        nodes.push((2, 1, NODE_TABLE_HEADER, 0, b""));
        let mut idx = 3u32;
        for _ in 0..201 {
            nodes.push((idx, 2, NODE_TABLE_CELL, 0, b""));
            idx += 1;
        }
        for _ in 0..100 {
            nodes.push((idx, 1, NODE_TABLE_ROW, 0, b""));
            idx += 1;
        }
        let input = encode_nodes(&nodes);
        assert_eq!(
            validate_and_index_wiki(&input, None).err(),
            Some(ShErrorCode::LimitExceeded)
        );
    }

    #[test]
    fn honors_cancel_token() {
        let token = ShCancelToken::new();
        token.cancel();
        let input = encode_nodes(&[(0, -1, NODE_DOCUMENT, 0, b"")]);
        assert_eq!(
            validate_and_index_wiki(&input, Some(&token)).err(),
            Some(ShErrorCode::Cancelled)
        );
    }
}
