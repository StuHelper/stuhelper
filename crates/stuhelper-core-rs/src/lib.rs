#![no_std]

extern crate alloc;

pub mod cancel;
pub mod error;
pub mod sha256;
pub mod wiki;

pub const SH_CORE_ABI_VERSION: u32 = 1;
pub const SH_CORE_CAP_WIKI_INDEX_V1: u64 = 1 << 0;
pub const SH_CORE_CAP_SHA256: u64 = 1 << 1;
pub const SH_CORE_CAPABILITIES: u64 = SH_CORE_CAP_WIKI_INDEX_V1 | SH_CORE_CAP_SHA256;
pub const SH_CORE_MAX_ALLOC_BYTES: usize = 8 * 1024 * 1024;
