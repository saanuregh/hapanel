#include "ui_internal.h"

#if !LV_USE_LINUX_DRM && !LV_USE_SDL

#include <poll.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

static struct {
    lv_display_t *disp;
    lv_indev_t *indev;
    uint8_t *draw_buf;
    uint8_t *frame_buf;
    int width;
    int height;
    int wake_fd;
    int32_t ptr_x;
    int32_t ptr_y;
    bool ptr_pressed;
} g_hl = {
    .wake_fd = -1,
};

static void headless_indev_read_cb(lv_indev_t *indev, lv_indev_data_t *data) {
    (void)indev;
    data->point.x = g_hl.ptr_x;
    data->point.y = g_hl.ptr_y;
    data->state = g_hl.ptr_pressed ? LV_INDEV_STATE_PRESSED : LV_INDEV_STATE_RELEASED;
}

const char *hapanel_ui_backend_name(void) {
    return "headless";
}

static void headless_flush_cb(lv_display_t *disp, const lv_area_t *area, uint8_t *px_map) {
    (void)area;
    if (g_hl.frame_buf && px_map) {
        size_t bytes = (size_t)g_hl.width * (size_t)g_hl.height * 4u;
        memcpy(g_hl.frame_buf, px_map, bytes);
    }
    lv_display_flush_ready(disp);
}

lv_display_t *ui_backend_init(int width, int height, int wake_fd) {
    if (width <= 0 || height <= 0) {
        return NULL;
    }
    size_t bytes = (size_t)width * (size_t)height * 4u;
    g_hl.draw_buf = (uint8_t *)calloc(1, bytes);
    g_hl.frame_buf = (uint8_t *)calloc(1, bytes);
    if (!g_hl.draw_buf || !g_hl.frame_buf) {
        free(g_hl.draw_buf);
        free(g_hl.frame_buf);
        g_hl.draw_buf = NULL;
        g_hl.frame_buf = NULL;
        return NULL;
    }
    g_hl.width = width;
    g_hl.height = height;
    g_hl.wake_fd = wake_fd;

    lv_display_t *disp = lv_display_create(width, height);
    if (!disp) {
        free(g_hl.draw_buf);
        free(g_hl.frame_buf);
        g_hl.draw_buf = NULL;
        g_hl.frame_buf = NULL;
        return NULL;
    }
    lv_display_set_color_format(disp, LV_COLOR_FORMAT_XRGB8888);
    lv_display_set_buffers(disp, g_hl.draw_buf, NULL, (uint32_t)bytes, LV_DISPLAY_RENDER_MODE_FULL);
    lv_display_set_flush_cb(disp, headless_flush_cb);
    g_hl.disp = disp;
    g_hl.indev = lv_indev_create();
    lv_indev_set_type(g_hl.indev, LV_INDEV_TYPE_POINTER);
    lv_indev_set_mode(g_hl.indev, LV_INDEV_MODE_EVENT);
    lv_indev_set_read_cb(g_hl.indev, headless_indev_read_cb);
    lv_indev_set_display(g_hl.indev, disp);
    return disp;
}

void ui_backend_destroy(void) {
    free(g_hl.draw_buf);
    free(g_hl.frame_buf);
    g_hl.draw_buf = NULL;
    g_hl.frame_buf = NULL;
    g_hl.indev = NULL;
    g_hl.disp = NULL;
    g_hl.width = 0;
    g_hl.height = 0;
    g_hl.wake_fd = -1;
    g_hl.ptr_x = 0;
    g_hl.ptr_y = 0;
    g_hl.ptr_pressed = false;
}

int ui_backend_wait(int timeout_ms) {
    if (g_hl.wake_fd < 0) {
        return 0;
    }
    struct pollfd pfd = { .fd = g_hl.wake_fd, .events = POLLIN, .revents = 0 };
    int rc = poll(&pfd, 1, timeout_ms);
    if (rc > 0 && (pfd.revents & POLLIN)) {
        uint64_t val = 0;
        ssize_t n = read(g_hl.wake_fd, &val, sizeof(val));
        (void)n;
    }
    return 0;
}

void ui_backend_wake(void) {
    if (g_hl.wake_fd >= 0) {
        uint64_t one = 1;
        ssize_t n = write(g_hl.wake_fd, &one, sizeof(one));
        (void)n;
    }
}

void hapanel_ui_headless_advance(uint32_t ms) {
    if (!g_hl.disp) {
        return;
    }
    if (ms == 0) {
        lv_timer_handler();
        return;
    }
    uint32_t rem = ms;
    while (rem > 0) {
        uint32_t step = rem > 20u ? 20u : rem;
        lv_tick_inc(step);
        lv_timer_handler();
        rem -= step;
    }
}

int hapanel_ui_headless_capture_rgb(uint8_t *out_rgb, size_t out_len) {
    if (!g_hl.disp || !g_hl.frame_buf || !out_rgb) {
        return -1;
    }
    size_t pixels = (size_t)g_hl.width * (size_t)g_hl.height;
    if (out_len < pixels * 3u) {
        return -2;
    }
    lv_refr_now(g_hl.disp);
    /* LVGL XRGB8888 on little-endian is B, G, R, X -> convert to packed R, G, B. */
    for (size_t i = 0; i < pixels; i++) {
        out_rgb[i * 3u + 0u] = g_hl.frame_buf[i * 4u + 2u];
        out_rgb[i * 3u + 1u] = g_hl.frame_buf[i * 4u + 1u];
        out_rgb[i * 3u + 2u] = g_hl.frame_buf[i * 4u + 0u];
    }
    return 0;
}

void hapanel_ui_headless_pointer(int32_t x, int32_t y, bool pressed) {
    if (!g_hl.indev) {
        return;
    }
    g_hl.ptr_x = x;
    g_hl.ptr_y = y;
    g_hl.ptr_pressed = pressed;
    lv_indev_read(g_hl.indev);
}

void hapanel_ui_headless_volume_key(int delta) {
    ui_push_volume_step(delta);
}

#endif /* !LV_USE_LINUX_DRM && !LV_USE_SDL */
