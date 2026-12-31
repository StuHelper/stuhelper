//! Thin versioned C ABI wrapper over `stuhelper-core-rs` (`sh_core_*` symbols).

use std::alloc::{Layout, alloc, alloc_zeroed, dealloc};
use std::ptr;
use std::slice;
use zeroize::Zeroize;

use stuhelper_core_rs::cancel::ShCancelToken;
use stuhelper_core_rs::error::ShErrorCode;
use stuhelper_core_rs::sha256::{
    SHA256_DIGEST_LEN, SHA256_MAX_CHUNK_BYTES, SHA256_MAX_ONESHOT_BYTES, Sha256State,
    sha256_oneshot,
};
use stuhelper_core_rs::wiki::{
    WIKI_MAX_INPUT_BYTES, WIKI_MAX_OUTPUT_BYTES, buffers_overlap, prepare_wiki_index,
};
use stuhelper_core_rs::{SH_CORE_ABI_VERSION, SH_CORE_CAPABILITIES, SH_CORE_MAX_ALLOC_BYTES};

#[repr(C)]
pub struct ShSha256Ctx {
    inner: Sha256State,
}

// The architecture and libc soname alone cannot distinguish OHOS from
// another musl platform. Keep a target-specific section in the linked image.
#[cfg(all(target_arch = "aarch64", target_env = "ohos"))]
#[unsafe(link_section = ".stuhelper.target")]
static OHOS_TARGET: [u8; 26] = *b"aarch64-unknown-linux-ohos";

#[unsafe(no_mangle)]
pub extern "C" fn sh_core_abi_version() -> u32 {
    #[cfg(all(target_arch = "aarch64", target_env = "ohos"))]
    std::hint::black_box(&OHOS_TARGET);
    SH_CORE_ABI_VERSION
}

#[unsafe(no_mangle)]
pub extern "C" fn sh_core_capabilities() -> u64 {
    SH_CORE_CAPABILITIES
}

#[unsafe(no_mangle)]
pub extern "C" fn sh_core_alloc(byte_len: u32) -> *mut u8 {
    let len = byte_len as usize;
    if len == 0 || len > SH_CORE_MAX_ALLOC_BYTES {
        return ptr::null_mut();
    }
    let Ok(layout) = Layout::from_size_align(len, 8) else {
        return ptr::null_mut();
    };
    // SAFETY: layout size > 0 and align is power of two.
    unsafe { alloc_zeroed(layout) }
}

/// # Safety
/// A non-null pointer must be a live allocation returned by `sh_core_alloc`
/// with this exact length. All other users must have released it.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn sh_core_free(ptr: *mut u8, byte_len: u32) {
    let len = byte_len as usize;
    if ptr.is_null() || len == 0 || len > SH_CORE_MAX_ALLOC_BYTES {
        return;
    }
    if let Ok(layout) = Layout::from_size_align(len, 8) {
        // SAFETY: caller passes pointer allocated by sh_core_alloc with matching byte_len.
        unsafe {
            slice::from_raw_parts_mut(ptr, len).zeroize();
            dealloc(ptr, layout);
        }
    }
}

fn new_handle<T>(value: T) -> *mut T {
    const { assert!(size_of::<T>() > 0) };
    // SAFETY: the nonzero layout matches Box::from_raw in the corresponding free.
    let handle = unsafe { alloc(Layout::new::<T>()).cast::<T>() };
    if !handle.is_null() {
        unsafe { handle.write(value) };
    }
    handle
}

#[unsafe(no_mangle)]
pub extern "C" fn sh_core_cancel_token_new() -> *mut ShCancelToken {
    new_handle(ShCancelToken::new())
}

/// # Safety
/// A non-null token must remain live for the duration of this call.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn sh_core_cancel_token_cancel(token: *mut ShCancelToken) {
    if token.is_null() {
        return;
    }
    // SAFETY: caller provides a valid ShCancelToken pointer created by sh_core_cancel_token_new.
    unsafe { (*token).cancel() };
}

/// # Safety
/// A non-null token must come from `sh_core_cancel_token_new`. All workers
/// and cancellation requests must have finished using it.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn sh_core_cancel_token_free(token: *mut ShCancelToken) {
    if token.is_null() {
        return;
    }
    // SAFETY: caller transfers ownership after all worker threads stop referencing token.
    let _ = unsafe { Box::from_raw(token) };
}

/// # Safety
/// Provide readable input, a writable length word and exclusive output storage
/// of the stated sizes. Keep any supplied token alive for the entire call.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn sh_core_wiki_index_v1(
    in_ptr: *const u8,
    in_len: u32,
    out_ptr: *mut u8,
    out_cap: u32,
    out_len: *mut u32,
    cancel_token: *const ShCancelToken,
) -> i32 {
    if out_len.is_null() || !out_len.is_aligned() {
        return ShErrorCode::InvalidArg.as_i32();
    }
    let len = in_len as usize;
    if len == 0 || in_ptr.is_null() {
        return ShErrorCode::InvalidArg.as_i32();
    }
    if len > WIKI_MAX_INPUT_BYTES || out_cap as usize > WIKI_MAX_OUTPUT_BYTES {
        return ShErrorCode::LimitExceeded.as_i32();
    }
    if buffers_overlap(
        in_ptr.addr(),
        len,
        out_ptr.addr(),
        out_cap as usize,
        out_len.addr(),
    ) {
        return ShErrorCode::InvalidArg.as_i32();
    }
    // SAFETY: caller guarantees valid buffer [in_ptr, in_ptr + len).
    let input = unsafe { slice::from_raw_parts(in_ptr, len) };
    // SAFETY: cancel_token is either null or a valid ShCancelToken pointer.
    let cancel = if cancel_token.is_null() {
        None
    } else {
        Some(unsafe { &*cancel_token })
    };

    let plan = match prepare_wiki_index(input, cancel) {
        Ok(v) => v,
        Err(e) => return e.as_i32(),
    };
    let required = match plan.encoded_len() {
        Ok(v) => v,
        Err(e) => return e.as_i32(),
    };

    // SAFETY: out_len checked non-null above.
    unsafe { *out_len = required as u32 };

    if (out_cap as usize) < required {
        return ShErrorCode::BufferTooSmall.as_i32();
    }
    if out_ptr.is_null() {
        return ShErrorCode::InvalidArg.as_i32();
    }
    // SAFETY: the caller owns the writable range. No initialized bytes are
    // assumed and the live input anchors do not overlap this range.
    let output = unsafe { slice::from_raw_parts_mut(out_ptr.cast(), required) };
    match plan.write_into(output) {
        Ok(()) => ShErrorCode::Ok.as_i32(),
        Err(e) => e.as_i32(),
    }
}

/// # Safety
/// Provide readable input for nonzero lengths and writable storage for the digest.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn sh_core_sha256_oneshot(
    in_ptr: *const u8,
    in_len: u32,
    out32_ptr: *mut u8,
    out_cap: u32,
) -> i32 {
    let len = in_len as usize;
    if len > SHA256_MAX_ONESHOT_BYTES {
        return ShErrorCode::LimitExceeded.as_i32();
    }
    if len > 0 && in_ptr.is_null() {
        return ShErrorCode::InvalidArg.as_i32();
    }
    if (out_cap as usize) < SHA256_DIGEST_LEN {
        return ShErrorCode::BufferTooSmall.as_i32();
    }
    if out32_ptr.is_null() {
        return ShErrorCode::InvalidArg.as_i32();
    }
    let input = if len == 0 {
        &[]
    } else {
        // SAFETY: non-null and valid for len bytes per caller contract.
        unsafe { slice::from_raw_parts(in_ptr, len) }
    };
    let digest = sha256_oneshot(input);
    // SAFETY: out32_ptr non-null and out_cap >= 32.
    unsafe {
        ptr::copy_nonoverlapping(digest.as_ptr(), out32_ptr, SHA256_DIGEST_LEN);
    }
    ShErrorCode::Ok.as_i32()
}

#[unsafe(no_mangle)]
pub extern "C" fn sh_core_sha256_stream_init() -> *mut ShSha256Ctx {
    new_handle(ShSha256Ctx {
        inner: Sha256State::new(),
    })
}

/// # Safety
/// The context must be live and exclusively borrowed. A nonempty chunk must
/// be readable for its stated length and disjoint from the context.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn sh_core_sha256_stream_update(
    ctx: *mut ShSha256Ctx,
    chunk_ptr: *const u8,
    chunk_len: u32,
) -> i32 {
    if ctx.is_null() {
        return ShErrorCode::InvalidArg.as_i32();
    }
    let len = chunk_len as usize;
    if len > SHA256_MAX_CHUNK_BYTES {
        return ShErrorCode::LimitExceeded.as_i32();
    }
    if len > 0 && chunk_ptr.is_null() {
        return ShErrorCode::InvalidArg.as_i32();
    }
    let chunk = if len == 0 {
        &[]
    } else {
        // SAFETY: non-null and valid for len bytes.
        unsafe { slice::from_raw_parts(chunk_ptr, len) }
    };
    // SAFETY: ctx checked non-null and owned by caller.
    let ok = unsafe { (*ctx).inner.update(chunk) };
    if ok {
        ShErrorCode::Ok.as_i32()
    } else {
        ShErrorCode::InvalidArg.as_i32()
    }
}

/// # Safety
/// The context must be live and exclusively borrowed. Provide writable digest
/// storage disjoint from the context.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn sh_core_sha256_stream_finalize(
    ctx: *mut ShSha256Ctx,
    out32_ptr: *mut u8,
    out_cap: u32,
) -> i32 {
    if ctx.is_null() {
        return ShErrorCode::InvalidArg.as_i32();
    }
    if (out_cap as usize) < SHA256_DIGEST_LEN {
        return ShErrorCode::BufferTooSmall.as_i32();
    }
    if out32_ptr.is_null() {
        return ShErrorCode::InvalidArg.as_i32();
    }
    let mut digest = [0u8; SHA256_DIGEST_LEN];
    // SAFETY: ctx checked non-null.
    let ok = unsafe { (*ctx).inner.finalize_into(&mut digest) };
    if !ok {
        return ShErrorCode::InvalidArg.as_i32();
    }
    // SAFETY: out32_ptr non-null and out_cap >= 32.
    unsafe {
        ptr::copy_nonoverlapping(digest.as_ptr(), out32_ptr, SHA256_DIGEST_LEN);
    }
    ShErrorCode::Ok.as_i32()
}

/// # Safety
/// A non-null context must be a live result of `sh_core_sha256_stream_init`
/// with no outstanding users.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn sh_core_sha256_stream_free(ctx: *mut ShSha256Ctx) {
    if ctx.is_null() {
        return;
    }
    // SAFETY: Drop zeroes internal Sha256State before freeing memory.
    let _ = unsafe { Box::from_raw(ctx) };
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn wiki_rejects_overlapping_ranges_and_distinguishes_version_errors() {
        let mut input = *b"SHWK\x01\0\0\0\x01\0\0\0\0\0\0\0\xff\xff\xff\xff\0\0\0\0";
        let original = input;
        let mut len = 88;
        let mut output = [0xa5u32; 4];
        let p = input.as_mut_ptr();
        let dest = output.as_mut_ptr();
        let wiki =
            |p, dst, length| unsafe { sh_core_wiki_index_v1(p, 24, dst, 16, length, ptr::null()) };
        assert_eq!(
            wiki(p, p.wrapping_add(1), &mut len),
            ShErrorCode::InvalidArg.as_i32()
        );
        assert_eq!(wiki(p, dest.cast(), dest), ShErrorCode::InvalidArg.as_i32());
        assert_eq!(input, original);
        input[4] = 2;
        assert_eq!(
            wiki(input.as_ptr(), dest.cast(), &mut len),
            ShErrorCode::AbiMismatch.as_i32()
        );
        assert_eq!(output, [0xa5; 4]);
        assert_eq!(len, 88);
    }

    #[test]
    fn c_abi_rejects_invalid_buffers_and_malformed_metadata() {
        let mut input = *b"SHWK\x01\0\0\0\x01\0\0\0\0\0\0\0\xff\xff\xff\xff\0\0\0\0";
        let mut out = [0u8; 32];
        let mut len = 0;
        let null = ptr::null_mut();
        let wiki = |p, n, dest, cap, size| unsafe {
            sh_core_wiki_index_v1(p, n, dest, cap, size, ptr::null())
        };
        let src = input.as_ptr();
        let dst = out.as_mut_ptr();
        assert_eq!(wiki(null, 24, dst, 32, &mut len), 2);
        assert_eq!(wiki(src, 0, dst, 32, &mut len), 2);
        assert_eq!(wiki(src, u32::MAX, dst, 32, &mut len), 3);
        assert_eq!(wiki(src, 24, null, 32, &mut len), 2);
        assert_eq!(wiki(src, 24, dst, 32, ptr::null_mut()), 2);
        assert_eq!(wiki(src, 24, dst, 15, &mut len), 4);
        assert_eq!(len, 16);
        assert_eq!(wiki(src, 23, dst, 32, &mut len), 5);
        input[22] = 1;
        let mut invalid = input.to_vec();
        invalid.push(0xff);
        assert_eq!(wiki(invalid.as_ptr(), 25, dst, 32, &mut len), 5);
        assert!(sh_core_alloc(u32::MAX).is_null());
        unsafe {
            sh_core_free(null, 32);
            sh_core_cancel_token_cancel(ptr::null_mut());
            sh_core_cancel_token_free(ptr::null_mut());
            sh_core_sha256_stream_free(ptr::null_mut());
            assert_eq!(sh_core_sha256_oneshot(null, 1, dst, 32), 2);
            assert_eq!(sh_core_sha256_oneshot(null, 0, null, 32), 2);
            assert_eq!(sh_core_sha256_oneshot(src, u32::MAX, dst, 32), 3);
            assert_eq!(sh_core_sha256_oneshot(src, 1, dst, 31), 4);
            let ctx = sh_core_sha256_stream_init();
            assert_eq!(sh_core_sha256_stream_update(ctx, null, 1), 2);
            assert_eq!(sh_core_sha256_stream_update(ctx, src, u32::MAX), 3);
            assert_eq!(sh_core_sha256_stream_finalize(ctx, dst, 31), 4);
            assert_eq!(sh_core_sha256_stream_finalize(ctx, dst, 32), 0);
            assert_eq!(sh_core_sha256_stream_update(ctx, src, 1), 2);
            assert_eq!(sh_core_sha256_stream_finalize(ctx, dst, 32), 2);
            sh_core_sha256_stream_free(ctx);
        }
    }

    #[test]
    fn c_abi_roundtrip_sha256_and_cancel() {
        assert_eq!(sh_core_abi_version(), 1);
        assert_eq!(sh_core_capabilities(), 3);

        let buf = sh_core_alloc(64);
        assert!(!buf.is_null());
        assert!(sh_core_alloc(0).is_null());
        unsafe { sh_core_free(buf, 64) };
        unsafe { sh_core_free(ptr::null_mut(), 0) };

        let mut out = [0u8; 32];
        let rc = unsafe { sh_core_sha256_oneshot(b"abc".as_ptr(), 3, out.as_mut_ptr(), 32) };
        assert_eq!(rc, 0);
        assert_eq!(out[0], 0xba);
        assert_eq!(out[31], 0xad);

        let ctx = sh_core_sha256_stream_init();
        assert!(!ctx.is_null());
        assert_eq!(
            unsafe { sh_core_sha256_stream_update(ctx, b"ab".as_ptr(), 2) },
            0
        );
        assert_eq!(
            unsafe { sh_core_sha256_stream_update(ctx, b"c".as_ptr(), 1) },
            0
        );
        let mut stream_out = [0u8; 32];
        assert_eq!(
            unsafe { sh_core_sha256_stream_finalize(ctx, stream_out.as_mut_ptr(), 32) },
            0
        );
        assert_eq!(stream_out, out);
        unsafe { sh_core_sha256_stream_free(ctx) };

        let tok = sh_core_cancel_token_new();
        assert!(!tok.is_null());
        unsafe { sh_core_cancel_token_cancel(tok) };
        unsafe { sh_core_cancel_token_free(tok) };
    }
}
