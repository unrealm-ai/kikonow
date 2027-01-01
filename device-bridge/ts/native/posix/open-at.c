// Node's fs API does not expose descriptor-relative openat/fstatat.
#ifdef __APPLE__
#define _DARWIN_C_SOURCE
#else
#define _POSIX_C_SOURCE 200809L
#endif
#define _FILE_OFFSET_BITS 64
#define NAPI_VERSION 8
#include <errno.h>
#include <fcntl.h>
#include <node_api.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>

enum open_kind { DIRECTORY, READ_FILE, CREATE_FILE };

static napi_value fail(napi_env env, const char *code) {
    napi_throw_error(env, code, code);
    return NULL;
}

static int ordinary_file(const struct stat *s, dev_t volume) {
    return S_ISREG(s->st_mode) && s->st_nlink == 1 && s->st_dev == volume;
}

// One component per call. The caller owns both parent and returned descriptor.
static napi_value open_at(napi_env env, napi_callback_info info) {
    napi_value args[3], result;
    size_t argc = 3, len = 0;
    int32_t parent, kind;
    char name[256];
    if (napi_get_cb_info(env, info, &argc, args, NULL, NULL) != napi_ok || argc != 3 ||
        napi_get_value_int32(env, args[0], &parent) != napi_ok ||
        napi_get_value_string_utf8(env, args[1], NULL, 0, &len) != napi_ok ||
        len == 0 || len >= sizeof(name) ||
        napi_get_value_string_utf8(env, args[1], name, sizeof(name), NULL) != napi_ok ||
        strlen(name) != len || strchr(name, '/') || !strcmp(name, ".") || !strcmp(name, "..") ||
        napi_get_value_int32(env, args[2], &kind) != napi_ok || kind < DIRECTORY || kind > CREATE_FILE) {
        return fail(env, "unsafe_path");
    }

    struct stat dir, before, after;
    if (fstat(parent, &dir) != 0 || !S_ISDIR(dir.st_mode)) return fail(env, "unsafe_path");
    int flags = O_CLOEXEC | O_NOFOLLOW;
    if (kind == READ_FILE) {
        if (fstatat(parent, name, &before, AT_SYMLINK_NOFOLLOW) != 0)
            return fail(env, errno == ENOENT ? "file_not_found" : "permission_denied");
        if (!ordinary_file(&before, dir.st_dev)) return fail(env, "unsafe_path");
        flags |= O_RDONLY | O_NONBLOCK;
    } else if (kind == DIRECTORY) {
        flags |= O_RDONLY | O_DIRECTORY;
    } else {
        flags |= O_WRONLY | O_CREAT | O_EXCL;
    }
    int fd = openat(parent, name, flags, 0600);
    if (fd < 0) {
        if (kind == CREATE_FILE && errno == EEXIST) return fail(env, "already_exists");
        if (kind == DIRECTORY || errno == ELOOP) return fail(env, "unsafe_path");
        return fail(env, "permission_denied");
    }
    // Never read a file that was exchanged between inspection and open.
    if (fstat(fd, &after) != 0 || after.st_dev != dir.st_dev ||
        (kind == DIRECTORY ? !S_ISDIR(after.st_mode) : !ordinary_file(&after, dir.st_dev)) ||
        (kind == READ_FILE && after.st_ino != before.st_ino) ||
        napi_create_int32(env, fd, &result) != napi_ok) {
        close(fd);
        return fail(env, kind == CREATE_FILE ? "outcome_unknown" : "unsafe_path");
    }
    return result;
}

// A worker tracks only descriptors opened by Node's own fs API. Pair native open with native close.
static napi_value close_child(napi_env env, napi_callback_info info) {
    napi_value arg;
    size_t argc = 1;
    int32_t fd;
    if (napi_get_cb_info(env, info, &argc, &arg, NULL, NULL) != napi_ok || argc != 1 ||
        napi_get_value_int32(env, arg, &fd) != napi_ok || close(fd) != 0) {
        return fail(env, "device_unavailable");
    }
    return NULL;
}

static napi_value init(napi_env env, napi_value exports) {
    napi_property_descriptor methods[] = {
        {.utf8name = "openAt", .method = open_at},
        {.utf8name = "closeChild", .method = close_child},
    };
    if (napi_define_properties(env, exports, 2, methods) != napi_ok) {
        return fail(env, "device_unavailable");
    }
    return exports;
}

NAPI_MODULE(posix, init)
