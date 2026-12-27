#ifndef STUHELPER_CORE_H
#define STUHELPER_CORE_H

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef struct ShCancelToken ShCancelToken;
typedef struct ShSha256Ctx ShSha256Ctx;

typedef enum ShErrorCode {
    SH_OK = 0,
    SH_ERR_CANCELLED = 1,
    SH_ERR_INVALID_ARG = 2,
    SH_ERR_LIMIT_EXCEEDED = 3,
    SH_ERR_BUFFER_TOO_SMALL = 4,
    SH_ERR_INVALID_STRUCTURE = 5,
    SH_ERR_ABI_MISMATCH = 6,
    SH_ERR_INTERNAL = 7
} ShErrorCode;

uint32_t sh_core_abi_version(void);
uint64_t sh_core_capabilities(void);

uint8_t* sh_core_alloc(uint32_t byte_len);
void sh_core_free(uint8_t* ptr, uint32_t byte_len);

ShCancelToken* sh_core_cancel_token_new(void);
void sh_core_cancel_token_cancel(ShCancelToken* token);
void sh_core_cancel_token_free(ShCancelToken* token);

int32_t sh_core_wiki_index_v1(
    const uint8_t* in_ptr,
    uint32_t in_len,
    uint8_t* out_ptr,
    uint32_t out_cap,
    uint32_t* out_len,
    const ShCancelToken* cancel_token
);

int32_t sh_core_sha256_oneshot(
    const uint8_t* in_ptr,
    uint32_t in_len,
    uint8_t* out32_ptr,
    uint32_t out_cap
);

ShSha256Ctx* sh_core_sha256_stream_init(void);
int32_t sh_core_sha256_stream_update(
    ShSha256Ctx* ctx,
    const uint8_t* chunk_ptr,
    uint32_t chunk_len
);
int32_t sh_core_sha256_stream_finalize(
    ShSha256Ctx* ctx,
    uint8_t* out32_ptr,
    uint32_t out_cap
);
void sh_core_sha256_stream_free(ShSha256Ctx* ctx);

#ifdef __cplusplus
}
#endif

#endif /* STUHELPER_CORE_H */
