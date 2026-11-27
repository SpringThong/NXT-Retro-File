/* SPDX-License-Identifier: GPL-3.0-only
 * AArch64 off_t and struct flock are already 64-bit. FFmpeg's large-file
 * headers select fcntl64, a GLIBC_2.28 name unavailable in older TrimUI ROMs.
 * Route that call to the ABI-equivalent AArch64 fcntl (GLIBC_2.17).
 */
#include <fcntl.h>
#include <stdarg.h>
#include <stdint.h>

int __wrap_fcntl64(int fd, int command, ...) {
    switch (command) {
        case F_GETFD: case F_GETFL: case F_GETOWN:
#ifdef F_GETSIG
        case F_GETSIG:
#endif
#ifdef F_GETLEASE
        case F_GETLEASE:
#endif
#ifdef F_GETPIPE_SZ
        case F_GETPIPE_SZ:
#endif
            return fcntl(fd, command);
    }
    va_list ap;
    va_start(ap, command);
    /* General-purpose variadic slots are 64 bits in the AArch64 ABI. The
       fcntl ABI accepts either a pointer or an integer in this same slot. */
    uintptr_t arg = va_arg(ap, uintptr_t);
    va_end(ap);
    return fcntl(fd, command, arg);
}
