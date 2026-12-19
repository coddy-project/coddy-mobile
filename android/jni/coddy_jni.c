#include <jni.h>

#include <limits.h>
#include <stdlib.h>
#include <string.h>

extern char *CoddyCall(char *root, char *request);

static void throw_by_name(JNIEnv *env, const char *class_name, const char *message) {
    jclass type = (*env)->FindClass(env, class_name);
    if (type != NULL) {
        (*env)->ThrowNew(env, type, message);
    }
}

static void throw_out_of_memory(JNIEnv *env) {
    throw_by_name(env, "java/lang/OutOfMemoryError", "Native allocation failed");
}

static char *copy_byte_array(JNIEnv *env, jbyteArray input, const char *name) {
    if (input == NULL) {
        throw_by_name(env, "java/lang/NullPointerException", name);
        return NULL;
    }

    jsize length = (*env)->GetArrayLength(env, input);
    if (length == INT_MAX) {
        throw_out_of_memory(env);
        return NULL;
    }

    char *copy = (char *) malloc((size_t) length + 1u);
    if (copy == NULL) {
        throw_out_of_memory(env);
        return NULL;
    }

    if (length > 0) {
        (*env)->GetByteArrayRegion(env, input, 0, length, (jbyte *) copy);
        if ((*env)->ExceptionCheck(env)) {
            free(copy);
            return NULL;
        }
    }
    copy[length] = '\0';

    if (memchr(copy, '\0', (size_t) length) != NULL) {
        free(copy);
        throw_by_name(env, "java/lang/IllegalArgumentException",
                      "NUL bytes cannot be represented by the Coddy C ABI");
        return NULL;
    }
    return copy;
}

JNIEXPORT jbyteArray JNICALL Java_dev_coddy_mobile_CoddyNative_call(
        JNIEnv *env, jclass unused, jbyteArray root_array, jbyteArray request_array) {
    (void) unused;

    char *root = copy_byte_array(env, root_array, "root");
    if (root == NULL) {
        return NULL;
    }
    char *request = copy_byte_array(env, request_array, "request");
    if (request == NULL) {
        free(root);
        return NULL;
    }

    char *result = CoddyCall(root, request);
    free(root);
    free(request);

    if (result == NULL) {
        throw_by_name(env, "java/lang/IllegalStateException", "CoddyCall returned NULL");
        return NULL;
    }

    size_t length = strlen(result);
    if (length > (size_t) INT_MAX) {
        free(result);
        throw_by_name(env, "java/lang/IllegalStateException", "CoddyCall response is too large");
        return NULL;
    }

    jbyteArray response = (*env)->NewByteArray(env, (jsize) length);
    if (response == NULL) {
        free(result);
        return NULL;
    }
    if (length > 0) {
        (*env)->SetByteArrayRegion(env, response, 0, (jsize) length, (const jbyte *) result);
    }

    /* CoddyCall ownership contract: copy first, then release with libc free(). */
    free(result);

    if ((*env)->ExceptionCheck(env)) {
        return NULL;
    }
    return response;
}
