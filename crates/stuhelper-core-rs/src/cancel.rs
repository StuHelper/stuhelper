use core::sync::atomic::{AtomicU32, Ordering};

/// Opaque cross-thread cancellation handle backed by AtomicU32 Release/Acquire.
/// Host callers must never dereference or mutate raw memory directly.
#[repr(C)]
pub struct ShCancelToken {
    flag: AtomicU32,
}

impl ShCancelToken {
    #[inline]
    pub const fn new() -> Self {
        Self {
            flag: AtomicU32::new(0),
        }
    }

    #[inline]
    pub fn cancel(&self) {
        self.flag.store(1, Ordering::Release);
    }

    #[inline]
    pub fn is_cancelled(&self) -> bool {
        self.flag.load(Ordering::Acquire) != 0
    }
}

impl Default for ShCancelToken {
    fn default() -> Self {
        Self::new()
    }
}
