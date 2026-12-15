#include "ui_internal.h"

#if LV_USE_SDL

#include <SDL2/SDL.h>

static struct {
    lv_display_t *disp;
    uint32_t wake_event;
} g_sdl;

const char *hapanel_ui_backend_name(void) {
    return "sdl2";
}

static uint32_t sdl_tick_ms(void) {
    return (uint32_t)SDL_GetTicks();
}

lv_display_t *ui_backend_init(int width, int height, int wake_fd) {
    (void)wake_fd;
    lv_tick_set_cb(sdl_tick_ms);

    lv_display_t *disp = lv_sdl_window_create(width, height);
    if (!disp) {
        return NULL;
    }
    lv_sdl_window_set_title(disp, "hapanel");
    lv_sdl_mouse_create();
    lv_sdl_mousewheel_create();

    g_sdl.disp = disp;
    g_sdl.wake_event = SDL_RegisterEvents(1);
    return disp;
}

void ui_backend_destroy(void) {
    g_sdl.disp = NULL;
}

int ui_backend_wait(int timeout_ms) {
    SDL_Event ev;
    if (timeout_ms < 0) {
        if (!SDL_WaitEvent(&ev)) {
            return 0;
        }
    } else {
        if (!SDL_WaitEventTimeout(&ev, timeout_ms)) {
            return 0;
        }
    }
    if (ev.type == SDL_QUIT) {
        return 1;
    }
    if (ev.type == SDL_WINDOWEVENT && ev.window.event == SDL_WINDOWEVENT_CLOSE) {
        return 1;
    }
    if (g_sdl.wake_event != (uint32_t)-1 && ev.type == g_sdl.wake_event) {
        return 0;
    }
    /* Push non-quit, non-wake events back so LVGL's SDL handler processes them. */
    SDL_PushEvent(&ev);
    return 0;
}

void ui_backend_wake(void) {
    if (g_sdl.wake_event != (uint32_t)-1) {
        SDL_Event ev;
        SDL_zero(ev);
        ev.type = g_sdl.wake_event;
        SDL_PushEvent(&ev);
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

#endif /* LV_USE_SDL */
