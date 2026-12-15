#define _GNU_SOURCE

#include "ui_internal.h"

#if LV_USE_LINUX_DRM

#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <libinput.h>
#include <libudev.h>
#include <linux/input-event-codes.h>
#include <poll.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>

static struct {
    lv_display_t *disp;
    lv_indev_t *indev;
    struct udev *udev;
    struct libinput *li;
    int wake_fd;
    int width;
    int height;
    int32_t x;
    int32_t y;
    bool pressed;
    bool pending_li;
    int32_t touch_slot;
} g_drm = {
    .wake_fd = -1,
    .touch_slot = -1,
};

const char *hapanel_ui_backend_name(void) {
#if LV_USE_OPENGLES
    return "drm-egl";
#else
    return "drm-software";
#endif
}

static uint32_t drm_tick_ms(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (uint32_t)((uint64_t)ts.tv_sec * 1000u + (uint64_t)ts.tv_nsec / 1000000u);
}

static int li_open_restricted(const char *path, int flags, void *user_data) {
    (void)user_data;
    int fd = open(path, flags | O_CLOEXEC);
    return fd < 0 ? -errno : fd;
}

static void li_close_restricted(int fd, void *user_data) {
    (void)user_data;
    close(fd);
}

static const struct libinput_interface li_iface = {
    .open_restricted = li_open_restricted,
    .close_restricted = li_close_restricted,
};

static void drm_indev_read_cb(lv_indev_t *indev, lv_indev_data_t *data) {
    (void)indev;
    data->point.x = g_drm.x;
    data->point.y = g_drm.y;
    data->state = g_drm.pressed ? LV_INDEV_STATE_PRESSED : LV_INDEV_STATE_RELEASED;
}

static void init_libinput_path_fallback(void) {
    g_drm.li = libinput_path_create_context(&li_iface, NULL);
    if (!g_drm.li) {
        return;
    }
    DIR *dir = opendir("/dev/input");
    if (!dir) {
        return;
    }
    struct dirent *ent;
    while ((ent = readdir(dir)) != NULL) {
        if (strncmp(ent->d_name, "event", 5) != 0) {
            continue;
        }
        char path[280];
        snprintf(path, sizeof(path), "/dev/input/%s", ent->d_name);
        libinput_path_add_device(g_drm.li, path);
    }
    closedir(dir);
}

static void init_libinput(void) {
    g_drm.udev = udev_new();
    if (g_drm.udev) {
        g_drm.li = libinput_udev_create_context(&li_iface, NULL, g_drm.udev);
        if (g_drm.li && libinput_udev_assign_seat(g_drm.li, "seat0") != 0) {
            libinput_unref(g_drm.li);
            g_drm.li = NULL;
        }
    }
    if (!g_drm.li) {
        init_libinput_path_fallback();
    }
    if (!g_drm.li) {
        return;
    }
    g_drm.indev = lv_indev_create();
    lv_indev_set_type(g_drm.indev, LV_INDEV_TYPE_POINTER);
    lv_indev_set_mode(g_drm.indev, LV_INDEV_MODE_EVENT);
    lv_indev_set_read_cb(g_drm.indev, drm_indev_read_cb);
    lv_indev_set_display(g_drm.indev, g_drm.disp);
}

static int32_t clamp_i32(int32_t v, int32_t lo, int32_t hi) {
    return v < lo ? lo : (v > hi ? hi : v);
}

static void flush_moved(bool *moved) {
    if (*moved) {
        lv_indev_read(g_drm.indev);
        *moved = false;
    }
}

static void process_libinput_events(void) {
    if (!g_drm.li || !g_drm.indev) {
        return;
    }
    libinput_dispatch(g_drm.li);
    g_drm.pending_li = false;
    bool moved = false;
    struct libinput_event *ev;
    while ((ev = libinput_get_event(g_drm.li)) != NULL) {
        enum libinput_event_type type = libinput_event_get_type(ev);
        bool state_changed = false;
        bool pressed_now = false;
        switch (type) {
        case LIBINPUT_EVENT_TOUCH_DOWN: {
            struct libinput_event_touch *tev = libinput_event_get_touch_event(ev);
            int32_t slot = libinput_event_touch_get_slot(tev);
            if (g_drm.touch_slot < 0 || g_drm.touch_slot == slot) {
                flush_moved(&moved);
                g_drm.touch_slot = slot;
                g_drm.x = clamp_i32((int32_t)libinput_event_touch_get_x_transformed(tev, (uint32_t)g_drm.width), 0, g_drm.width - 1);
                g_drm.y = clamp_i32((int32_t)libinput_event_touch_get_y_transformed(tev, (uint32_t)g_drm.height), 0, g_drm.height - 1);
                g_drm.pressed = true;
                state_changed = true;
                pressed_now = true;
            }
            break;
        }
        case LIBINPUT_EVENT_TOUCH_MOTION: {
            struct libinput_event_touch *tev = libinput_event_get_touch_event(ev);
            if (libinput_event_touch_get_slot(tev) == g_drm.touch_slot) {
                g_drm.x = clamp_i32((int32_t)libinput_event_touch_get_x_transformed(tev, (uint32_t)g_drm.width), 0, g_drm.width - 1);
                g_drm.y = clamp_i32((int32_t)libinput_event_touch_get_y_transformed(tev, (uint32_t)g_drm.height), 0, g_drm.height - 1);
                moved = true;
            }
            break;
        }
        case LIBINPUT_EVENT_TOUCH_UP: {
            struct libinput_event_touch *tev = libinput_event_get_touch_event(ev);
            if (libinput_event_touch_get_slot(tev) == g_drm.touch_slot) {
                flush_moved(&moved);
                g_drm.touch_slot = -1;
                g_drm.pressed = false;
                state_changed = true;
            }
            break;
        }
        case LIBINPUT_EVENT_TOUCH_CANCEL: {
            if (g_drm.touch_slot >= 0 || g_drm.pressed) {
                flush_moved(&moved);
                g_drm.touch_slot = -1;
                g_drm.pressed = false;
                state_changed = true;
            }
            break;
        }
        case LIBINPUT_EVENT_POINTER_MOTION_ABSOLUTE: {
            struct libinput_event_pointer *pev = libinput_event_get_pointer_event(ev);
            g_drm.x = clamp_i32((int32_t)libinput_event_pointer_get_absolute_x_transformed(pev, (uint32_t)g_drm.width), 0, g_drm.width - 1);
            g_drm.y = clamp_i32((int32_t)libinput_event_pointer_get_absolute_y_transformed(pev, (uint32_t)g_drm.height), 0, g_drm.height - 1);
            moved = true;
            break;
        }
        case LIBINPUT_EVENT_POINTER_MOTION: {
            struct libinput_event_pointer *pev = libinput_event_get_pointer_event(ev);
            g_drm.x = clamp_i32(g_drm.x + (int32_t)libinput_event_pointer_get_dx(pev), 0, g_drm.width - 1);
            g_drm.y = clamp_i32(g_drm.y + (int32_t)libinput_event_pointer_get_dy(pev), 0, g_drm.height - 1);
            moved = true;
            break;
        }
        case LIBINPUT_EVENT_POINTER_BUTTON: {
            struct libinput_event_pointer *pev = libinput_event_get_pointer_event(ev);
            if (libinput_event_pointer_get_button(pev) == BTN_LEFT) {
                flush_moved(&moved);
                g_drm.pressed = (libinput_event_pointer_get_button_state(pev) == LIBINPUT_BUTTON_STATE_PRESSED);
                state_changed = true;
                pressed_now = g_drm.pressed;
            }
            break;
        }
        case LIBINPUT_EVENT_KEYBOARD_KEY: {
            struct libinput_event_keyboard *kev = libinput_event_get_keyboard_event(ev);
            if (libinput_event_keyboard_get_key_state(kev) == LIBINPUT_KEY_STATE_PRESSED) {
                uint32_t key = libinput_event_keyboard_get_key(kev);
                if (key == KEY_VOLUMEUP) {
                    ui_push_volume_step(1);
                } else if (key == KEY_VOLUMEDOWN) {
                    ui_push_volume_step(-1);
                }
            }
            break;
        }
        default:
            break;
        }
        libinput_event_destroy(ev);
        if (state_changed) {
            lv_indev_read(g_drm.indev);
            if (pressed_now) {
                /* Force the refresh timer ready so the next step paints a pressed frame before any queued release. */
                lv_timer_t *refr = lv_display_get_refr_timer(g_drm.disp);
                if (refr) {
                    lv_timer_ready(refr);
                }
                g_drm.pending_li = (libinput_next_event_type(g_drm.li) != LIBINPUT_EVENT_NONE);
                return;
            }
        }
    }
    flush_moved(&moved);
}

lv_display_t *ui_backend_init(int width, int height, int wake_fd) {
    lv_tick_set_cb(drm_tick_ms);
    g_drm.wake_fd = wake_fd;
    g_drm.pending_li = false;
    g_drm.touch_slot = -1;

    lv_display_t *disp = lv_linux_drm_create();
    if (!disp) {
        return NULL;
    }
    char *dev = lv_linux_drm_find_device_path();
    if (!dev || lv_linux_drm_set_file(disp, dev, -1) != LV_RESULT_OK) {
        free(dev);
        return NULL;
    }
    free(dev);

    g_drm.disp = disp;
    g_drm.width = lv_display_get_horizontal_resolution(disp);
    g_drm.height = lv_display_get_vertical_resolution(disp);
    if (g_drm.width <= 0) g_drm.width = width;
    if (g_drm.height <= 0) g_drm.height = height;

    init_libinput();
    return disp;
}

void ui_backend_destroy(void) {
    if (g_drm.li) {
        libinput_unref(g_drm.li);
        g_drm.li = NULL;
    }
    if (g_drm.udev) {
        udev_unref(g_drm.udev);
        g_drm.udev = NULL;
    }
    g_drm.indev = NULL;
    g_drm.disp = NULL;
    g_drm.pending_li = false;
    g_drm.wake_fd = -1;
}

int ui_backend_wait(int timeout_ms) {
    struct pollfd fds[2];
    nfds_t nfds = 0;
    int wake_idx = -1;
    int li_idx = -1;

    if (g_drm.wake_fd >= 0) {
        wake_idx = (int)nfds;
        fds[nfds].fd = g_drm.wake_fd;
        fds[nfds].events = POLLIN;
        fds[nfds].revents = 0;
        nfds++;
    }
    if (g_drm.li) {
        li_idx = (int)nfds;
        fds[nfds].fd = libinput_get_fd(g_drm.li);
        fds[nfds].events = POLLIN;
        fds[nfds].revents = 0;
        nfds++;
    }
    if (nfds == 0) {
        if (timeout_ms > 0) {
            usleep((useconds_t)timeout_ms * 1000u);
        }
        return 0;
    }
    int poll_ms = g_drm.pending_li ? 0 : timeout_ms;
    int rc = poll(fds, nfds, poll_ms);
    if (rc > 0 && wake_idx >= 0 && (fds[wake_idx].revents & POLLIN)) {
        uint64_t val = 0;
        ssize_t n = read(g_drm.wake_fd, &val, sizeof(val));
        (void)n;
    }
    if (g_drm.pending_li || (rc > 0 && li_idx >= 0 && (fds[li_idx].revents & POLLIN))) {
        process_libinput_events();
    }
    return 0;
}

void ui_backend_wake(void) {
    if (g_drm.wake_fd >= 0) {
        uint64_t one = 1;
        ssize_t n = write(g_drm.wake_fd, &one, sizeof(one));
        (void)n;
    }
}

void hapanel_ui_headless_advance(uint32_t ms) {
    (void)ms;
}

int hapanel_ui_headless_capture_rgb(uint8_t *out_rgb, size_t out_len) {
    (void)out_rgb;
    (void)out_len;
    return -1;
}

void hapanel_ui_headless_pointer(int32_t x, int32_t y, bool pressed) {
    (void)x;
    (void)y;
    (void)pressed;
}

void hapanel_ui_headless_volume_key(int delta) {
    (void)delta;
}

#endif /* LV_USE_LINUX_DRM */
