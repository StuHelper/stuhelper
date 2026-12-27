#[repr(i32)]
#[derive(Debug, Copy, Clone, PartialEq, Eq)]
pub enum ShErrorCode {
    Ok = 0,
    Cancelled = 1,
    InvalidArg = 2,
    LimitExceeded = 3,
    BufferTooSmall = 4,
    InvalidStructure = 5,
    AbiMismatch = 6,
    Internal = 7,
}

impl ShErrorCode {
    #[inline]
    pub const fn as_i32(self) -> i32 {
        self as i32
    }
}
