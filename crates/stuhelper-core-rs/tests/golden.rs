use serde_json::{Value, json};
use stuhelper_core_rs::sha256::{Sha256State, sha256_oneshot};
use stuhelper_core_rs::wiki::validate_and_index_wiki;

fn push_node(buf: &mut Vec<u8>, index: u32, parent: i32, kind: u8, level: u8, anchor: &str) {
    buf.extend(index.to_le_bytes());
    buf.extend(parent.to_le_bytes());
    buf.extend([kind, level]);
    buf.extend((anchor.len() as u16).to_le_bytes());
    buf.extend(anchor.as_bytes());
}

#[test]
fn shared_wiki_and_sha256_vectors() {
    let vectors: Value = serde_json::from_str(include_str!("wiki_vectors.json")).unwrap();
    for case in vectors["wiki"].as_array().unwrap() {
        let mut buf = b"SHWK\x01\0\0\0\0\0\0\0".to_vec();
        push_node(&mut buf, 0, -1, 0, 0, "");
        let mut index = 1u32;
        for run in case["runs"].as_array().unwrap() {
            let mut parent = run["parent"].as_i64().unwrap() as i32;
            for _ in 0..run["count"].as_u64().unwrap_or(1) {
                push_node(
                    &mut buf,
                    index,
                    parent,
                    run["kind"].as_u64().unwrap() as u8,
                    run["level"].as_u64().unwrap_or(0) as u8,
                    run["anchor"].as_str().unwrap_or(""),
                );
                parent += run["step"].as_i64().unwrap_or(0) as i32;
                index += 1;
            }
        }
        buf[8..12].copy_from_slice(&index.to_le_bytes());
        match validate_and_index_wiki(&buf, None) {
            Ok(idx) => {
                let blocks: Vec<_> = idx
                    .blocks
                    .iter()
                    .map(|b| {
                        json!([
                            b.root_node_index,
                            b.end_node_index,
                            b.kind,
                            b.level,
                            b.flags
                        ])
                    })
                    .collect();
                let headings: Vec<_> = idx
                    .headings
                    .iter()
                    .map(|h| {
                        json!([
                            h.node_index,
                            h.block_index,
                            h.level,
                            std::str::from_utf8(h.anchor).unwrap()
                        ])
                    })
                    .collect();
                assert_eq!(
                    json!({"depth":idx.max_depth,"blocks":blocks,"headings":headings}),
                    case["expected"],
                    "{}",
                    case["name"]
                );
            }
            Err(error) => assert_eq!(error.as_i32(), case["error"], "{}", case["name"]),
        }
    }
    for case in vectors["sha256"].as_array().unwrap() {
        let mut ctx = Sha256State::new();
        let mut input = Vec::new();
        for chunk in case["chunks"].as_array().unwrap() {
            let bytes = chunk.as_str().unwrap().as_bytes();
            input.extend(bytes);
            assert!(ctx.update(bytes));
        }
        let mut digest = [0; 32];
        assert!(ctx.finalize_into(&mut digest));
        assert_eq!(digest, sha256_oneshot(&input));
        assert_eq!(
            digest
                .iter()
                .map(|b| format!("{b:02x}"))
                .collect::<String>(),
            case["hex"]
        );
    }
}
