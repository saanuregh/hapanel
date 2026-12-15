#include "ui_internal.h"

#include <math.h>
#include <stdlib.h>

#ifndef M_PI
#define M_PI 3.14159265358979323846
#endif

/* ---------- Page Sky Backdrop (cached offscreen canvas) ---------- */

typedef struct {
    ui_rgb_t top;
    ui_rgb_t middle;
    ui_rgb_t glow;
    lv_obj_t *scr;
    lv_obj_t *canvas;
    lv_draw_buf_t *buf;
} backdrop_ctx_t;

static void backdrop_delete_cb(lv_event_t *e) {
    backdrop_ctx_t *ctx = (backdrop_ctx_t *)lv_event_get_user_data(e);
    if (!ctx) {
        return;
    }
    if (ctx->scr) {
        lv_obj_set_user_data(ctx->scr, NULL);
    }
    if (ctx->buf) {
        lv_draw_buf_destroy(ctx->buf);
        ctx->buf = NULL;
    }
    free(ctx);
}

static void render_backdrop_canvas(backdrop_ctx_t *ctx) {
    if (!ctx || !ctx->canvas || !ctx->buf) {
        return;
    }
    float w = (float)ctx->buf->header.w;
    float h = (float)ctx->buf->header.h;

    lv_layer_t layer;
    lv_canvas_init_layer(ctx->canvas, &layer);

    lv_draw_vector_dsc_t *dsc = lv_draw_vector_dsc_create(&layer);
    lv_vector_path_t *bg = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_MEDIUM);
    lv_vector_path_append_rectangle(bg, 0.0f, 0.0f, w, h, 0, 0);

    lv_grad_stop_t stops[3] = {
        { .color = ui_color(ctx->top),          .opa = LV_OPA_COVER, .frac = 0 },
        { .color = ui_color(ctx->middle),       .opa = LV_OPA_COVER, .frac = 89 },
        { .color = ui_color(UI_COL_BACKGROUND), .opa = LV_OPA_COVER, .frac = 184 },
    };
    lv_draw_vector_dsc_set_fill_opa(dsc, LV_OPA_COVER);
    lv_draw_vector_dsc_set_fill_linear_gradient(dsc, 0.0f, 0.0f, 0.0f, h);
    lv_draw_vector_dsc_set_fill_gradient_color_stops(dsc, stops, 3);
    lv_draw_vector_dsc_set_stroke_opa(dsc, LV_OPA_TRANSP);
    lv_draw_vector_dsc_add_path(dsc, bg);

    lv_vector_path_t *glow = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_MEDIUM);
    float cx = w * 0.85f;
    float cy = 0.0f;
    float rad = w * 0.55f;
    lv_fpoint_t c = { cx, cy };
    lv_vector_path_append_circle(glow, &c, rad, rad);
    lv_grad_stop_t gstops[2] = {
        { .color = ui_color(ctx->glow), .opa = 128, .frac = 0 },
        { .color = ui_color(ctx->glow), .opa = 0,   .frac = 179 },
    };
    lv_draw_vector_dsc_set_fill_radial_gradient(dsc, cx, cy, rad);
    lv_draw_vector_dsc_set_fill_gradient_color_stops(dsc, gstops, 2);
    lv_draw_vector_dsc_add_path(dsc, glow);

    lv_draw_vector(dsc);
    lv_vector_path_delete(glow);
    lv_vector_path_delete(bg);
    lv_draw_vector_dsc_delete(dsc);

    lv_canvas_finish_layer(ctx->canvas, &layer);
}

void ui_attach_backdrop(lv_obj_t *scr) {
    int32_t w = lv_obj_get_width(scr);
    int32_t h = lv_obj_get_height(scr);
    if (w <= 0 || h <= 0) {
        return;
    }
    backdrop_ctx_t *ctx = (backdrop_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return;
    }
    ctx->buf = lv_draw_buf_create((uint32_t)w, (uint32_t)h, LV_COLOR_FORMAT_XRGB8888, LV_STRIDE_AUTO);
    if (!ctx->buf) {
        free(ctx);
        return;
    }
    ctx->top = 0x111a3au;
    ctx->middle = 0x0b1128u;
    ctx->glow = 0x3b3f8au;
    ctx->scr = scr;

    ctx->canvas = lv_canvas_create(scr);
    if (!ctx->canvas) {
        lv_draw_buf_destroy(ctx->buf);
        free(ctx);
        return;
    }
    lv_obj_remove_style_all(ctx->canvas);
    lv_obj_set_pos(ctx->canvas, 0, 0);
    lv_obj_set_size(ctx->canvas, w, h);
    lv_obj_set_clickable(ctx->canvas, false);
    ui_set_scrollable(ctx->canvas, false);
    lv_canvas_set_draw_buf(ctx->canvas, ctx->buf);
    lv_obj_add_event_cb(ctx->canvas, backdrop_delete_cb, LV_EVENT_DELETE, ctx);
    lv_obj_set_user_data(scr, ctx);

    render_backdrop_canvas(ctx);
}

void ui_backdrop_update(lv_obj_t *scr, const ui_backdrop_t *b) {
    backdrop_ctx_t *ctx = scr ? (backdrop_ctx_t *)lv_obj_get_user_data(scr) : NULL;
    if (!ctx || !b) {
        return;
    }
    if (ctx->top == b->top && ctx->middle == b->middle && ctx->glow == b->glow) {
        return;
    }
    ctx->top = b->top;
    ctx->middle = b->middle;
    ctx->glow = b->glow;
    render_backdrop_canvas(ctx);
}

/* ---------- Weather Card & Sheet Sky ---------- */

typedef struct {
    ui_weather_scene_t scene;
    bool night;
    ui_rgb_t sky_top;
    ui_rgb_t sky_bottom;
    float radius_logical;
} weather_sky_ctx_t;

static void free_sky_on_delete(lv_event_t *e) {
    free(lv_event_get_user_data(e));
}

static float pos_fmod(float a, float m) {
    if (m <= 0.0f) {
        return 0.0f;
    }
    float r = fmodf(a, m);
    return r < 0.0f ? r + m : r;
}

static void draw_weather_sky_cb(lv_event_t *e) {
    weather_sky_ctx_t *ctx = (weather_sky_ctx_t *)lv_event_get_user_data(e);
    if (!ctx) {
        return;
    }
    lv_obj_t *obj = lv_event_get_target_obj(e);
    lv_layer_t *layer = lv_event_get_layer(e);
    lv_area_t a;
    lv_obj_get_coords(obj, &a);
    float sc = ui_scale();
    float x1 = (float)a.x1;
    float y1 = (float)a.y1;
    float w = (float)(a.x2 - a.x1 + 1);
    float h = (float)(a.y2 - a.y1 + 1);
    float r = ctx->radius_logical * sc;
    float t = ui_motion_t();
    bool sunlit = (ctx->scene == UI_SCENE_CLEAR || ctx->scene == UI_SCENE_PARTLY_CLOUDY);

    lv_draw_vector_dsc_t *dsc = lv_draw_vector_dsc_create(layer);
    lv_draw_vector_dsc_set_stroke_opa(dsc, LV_OPA_TRANSP);

    /* Base 165deg sky gradient */
    lv_vector_path_t *base = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_MEDIUM);
    lv_vector_path_append_rectangle(base, x1, y1, w, h, r, r);
    lv_grad_stop_t bg_stops[2] = {
        { .color = ui_color(ctx->sky_top),    .opa = LV_OPA_COVER, .frac = 0 },
        { .color = ui_color(ctx->sky_bottom), .opa = LV_OPA_COVER, .frac = 255 },
    };
    lv_draw_vector_dsc_set_fill_opa(dsc, LV_OPA_COVER);
    lv_draw_vector_dsc_set_fill_linear_gradient(dsc, x1 + w * 0.13f, y1, x1 + w * 0.87f, y1 + h);
    lv_draw_vector_dsc_set_fill_gradient_color_stops(dsc, bg_stops, 2);
    lv_draw_vector_dsc_add_path(dsc, base);
    lv_vector_path_delete(base);

    /* Sun or moon breathing glow */
    if (sunlit) {
        float breath = 0.85f + 0.15f * sinf(t * (float)(40.0 * M_PI / 180.0));
        float gcx = x1 + w - 100.0f * sc;
        float gcy = y1 + 40.0f * sc;
        float grad = 115.0f * sc * breath;
        uint32_t gcol = ctx->night ? 0xc9d4ffu : 0xffd36au;
        uint8_t gopa = (ctx->scene == UI_SCENE_CLEAR) ? 107 : 56;
        lv_vector_path_t *gp = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_MEDIUM);
        lv_vector_path_append_rectangle(gp, x1, y1, w, h, r, r);
        lv_grad_stop_t gstops[2] = {
            { .color = ui_color(gcol), .opa = gopa, .frac = 0 },
            { .color = ui_color(gcol), .opa = 0,    .frac = 179 },
        };
        lv_draw_vector_dsc_set_fill_radial_gradient(dsc, gcx, gcy, grad);
        lv_draw_vector_dsc_set_fill_gradient_color_stops(dsc, gstops, 2);
        lv_draw_vector_dsc_add_path(dsc, gp);
        lv_vector_path_delete(gp);
    }

    float by = y1 + r;
    float bh = fmaxf(1.0f, h - 2.0f * r);

    /* Stars on clear/partly-cloudy nights */
    if (ctx->night && sunlit) {
        for (int i = 0; i < 12; i++) {
            float sx = x1 + pos_fmod((float)(i * 97 + 13) * sc, w);
            float sy = by + pos_fmod((float)(i * 41 + 7) * sc, bh * 0.55f);
            float sr = ((i % 3) == 0 ? 1.0f : 0.7f) * sc;
            float phase = t * (float)((25 + i * 3) * M_PI / 180.0) + (float)(i * 40 * M_PI / 180.0);
            uint8_t opa = (uint8_t)lroundf((0.25f + 0.5f * fabsf(sinf(phase))) * 255.0f);
            lv_vector_path_t *sp = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_LOW);
            lv_fpoint_t pt = { sx, sy };
            lv_vector_path_append_circle(sp, &pt, sr, sr);
            lv_draw_vector_dsc_set_fill_color(dsc, ui_color(UI_COL_BRIGHT));
            lv_draw_vector_dsc_set_fill_opa(dsc, opa);
            lv_draw_vector_dsc_add_path(dsc, sp);
            lv_vector_path_delete(sp);
        }
    }

    /* Drifting clouds */
    if (ctx->scene != UI_SCENE_CLEAR && ctx->scene != UI_SCENE_FOG && ctx->scene != UI_SCENE_WINDY) {
        uint8_t copa = (ctx->scene == UI_SCENE_PARTLY_CLOUDY) ? 20 : 31;
        for (int i = 0; i < 2; i++) {
            float span = w + 260.0f * sc;
            float cx = x1 + pos_fmod((t * (6.0f + (float)i * 3.0f) + (float)i * 170.0f) * sc, span) - 200.0f * sc;
            float cy = by + (6.0f + (float)i * 30.0f) * sc;
            float cw = (220.0f - (float)i * 30.0f) * sc;
            float ch = (70.0f - (float)i * 10.0f) * sc;
            lv_fpoint_t cc = { cx + cw * 0.5f, cy + ch * 0.5f };
            lv_vector_path_t *cp = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_MEDIUM);
            lv_vector_path_append_circle(cp, &cc, cw * 0.5f, ch * 0.5f);
            lv_grad_stop_t cstops[2] = {
                { .color = ui_color(UI_COL_BRIGHT), .opa = copa, .frac = 0 },
                { .color = ui_color(UI_COL_BRIGHT), .opa = 0,    .frac = 179 },
            };
            lv_draw_vector_dsc_set_fill_opa(dsc, LV_OPA_COVER);
            lv_draw_vector_dsc_set_fill_radial_gradient(dsc, cc.x, cc.y, cw * 0.5f);
            lv_draw_vector_dsc_set_fill_gradient_color_stops(dsc, cstops, 2);
            lv_draw_vector_dsc_add_path(dsc, cp);
            lv_vector_path_delete(cp);
        }
    }

    /* Fog bands */
    if (ctx->scene == UI_SCENE_FOG) {
        for (int i = 0; i < 3; i++) {
            float fx = x1 + (-60.0f + 40.0f * sinf(t * (float)((10 + i * 4) * M_PI / 180.0) + (float)(i * 70 * M_PI / 180.0))) * sc;
            float fy = by + (14.0f + (float)i * 56.0f) * sc;
            float fw = w * 0.9f;
            float fh = 46.0f * sc;
            lv_fpoint_t fc = { fx + fw * 0.5f, fy + fh * 0.5f };
            lv_vector_path_t *fp = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_MEDIUM);
            lv_vector_path_append_circle(fp, &fc, fw * 0.5f, fh * 0.5f);
            lv_grad_stop_t fstops[2] = {
                { .color = ui_color(UI_COL_BRIGHT), .opa = 18, .frac = 0 },
                { .color = ui_color(UI_COL_BRIGHT), .opa = 0,  .frac = 179 },
            };
            lv_draw_vector_dsc_set_fill_opa(dsc, LV_OPA_COVER);
            lv_draw_vector_dsc_set_fill_radial_gradient(dsc, fc.x, fc.y, fw * 0.5f);
            lv_draw_vector_dsc_set_fill_gradient_color_stops(dsc, fstops, 2);
            lv_draw_vector_dsc_add_path(dsc, fp);
            lv_vector_path_delete(fp);
        }
    }

    /* Rain streaks */
    if (ctx->scene == UI_SCENE_RAIN || ctx->scene == UI_SCENE_POURING || ctx->scene == UI_SCENE_LIGHTNING) {
        int drops = (ctx->scene == UI_SCENE_RAIN) ? 10 : 16;
        float dx_slant = sinf((float)(12.0 * M_PI / 180.0));
        lv_vector_path_t *rp = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_LOW);
        for (int i = 0; i < drops; i++) {
            float speed = 0.9f + (float)((i * 7) % 5) / 10.0f;
            float rx = x1 + pos_fmod((float)(i * 79 + 11) * sc, w);
            float ry = by + pos_fmod((t * 160.0f * speed + (float)(i * 37)) * sc, bh + 40.0f * sc) - 30.0f * sc;
            float rh = (14.0f + (float)(i % 3) * 4.0f) * sc;
            if (ry + rh < by || ry > by + bh) {
                continue;
            }
            lv_fpoint_t p0 = { rx, ry };
            lv_fpoint_t p1 = { rx - rh * dx_slant, ry + rh };
            lv_vector_path_move_to(rp, &p0);
            lv_vector_path_line_to(rp, &p1);
        }
        lv_draw_vector_dsc_set_fill_opa(dsc, LV_OPA_TRANSP);
        lv_draw_vector_dsc_set_stroke_color(dsc, ui_color(0x9ec9ffu));
        lv_draw_vector_dsc_set_stroke_opa(dsc, 115);
        lv_draw_vector_dsc_set_stroke_width(dsc, 1.4f * sc);
        lv_draw_vector_dsc_set_stroke_cap(dsc, LV_VECTOR_STROKE_CAP_ROUND);
        lv_draw_vector_dsc_add_path(dsc, rp);
        lv_vector_path_delete(rp);
        lv_draw_vector_dsc_set_stroke_opa(dsc, LV_OPA_TRANSP);
    }

    /* Snow flakes */
    if (ctx->scene == UI_SCENE_SNOW) {
        lv_vector_path_t *sp = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_LOW);
        for (int i = 0; i < 12; i++) {
            float sx = x1 + pos_fmod((float)(i * 97) * sc, w) +
                       10.0f * sc * sinf(t * (float)(50.0 * M_PI / 180.0) + (float)(i * 30 * M_PI / 180.0));
            float sy = by + pos_fmod((t * (18.0f + (float)(i % 4) * 6.0f) + (float)(i * 29)) * sc, bh + 10.0f * sc) - 6.0f * sc;
            float sr = (1.5f + (float)(i % 3) * 0.5f) * sc;
            if (sy + sr < by || sy - sr > by + bh) {
                continue;
            }
            lv_fpoint_t pt = { sx, sy };
            lv_vector_path_append_circle(sp, &pt, sr, sr);
        }
        lv_draw_vector_dsc_set_fill_color(dsc, ui_color(UI_COL_BRIGHT));
        lv_draw_vector_dsc_set_fill_opa(dsc, 178);
        lv_draw_vector_dsc_add_path(dsc, sp);
        lv_vector_path_delete(sp);
    }

    /* Wind streaks */
    if (ctx->scene == UI_SCENE_WINDY) {
        lv_vector_path_t *wp = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_LOW);
        for (int i = 0; i < 4; i++) {
            float wx = x1 + pos_fmod((t * (90.0f + (float)i * 20.0f) + (float)(i * 120)) * sc, w + 160.0f * sc) - 120.0f * sc;
            float wy = by + bh * ((float)i + 0.5f) / 4.0f;
            float wl = (70.0f + (float)(i % 3) * 30.0f) * sc;
            lv_fpoint_t p0 = { fmaxf(x1, wx), wy };
            lv_fpoint_t p1 = { fminf(x1 + w, wx + wl), wy };
            if (p1.x > p0.x) {
                lv_vector_path_move_to(wp, &p0);
                lv_vector_path_line_to(wp, &p1);
            }
        }
        lv_draw_vector_dsc_set_fill_opa(dsc, LV_OPA_TRANSP);
        lv_draw_vector_dsc_set_stroke_color(dsc, ui_color(UI_COL_BRIGHT));
        lv_draw_vector_dsc_set_stroke_opa(dsc, 56);
        lv_draw_vector_dsc_set_stroke_width(dsc, 1.5f * sc);
        lv_draw_vector_dsc_set_stroke_cap(dsc, LV_VECTOR_STROKE_CAP_ROUND);
        lv_draw_vector_dsc_add_path(dsc, wp);
        lv_vector_path_delete(wp);
        lv_draw_vector_dsc_set_stroke_opa(dsc, LV_OPA_TRANSP);
    }

    /* Lightning flash */
    if (ctx->scene == UI_SCENE_LIGHTNING) {
        float phase = pos_fmod(t, 6.5f);
        uint8_t lopa = phase < 0.12f ? 41 : (phase < 0.20f ? 13 : 0);
        if (lopa > 0) {
            lv_vector_path_t *lp = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_LOW);
            lv_vector_path_append_rectangle(lp, x1, y1, w, h, r, r);
            lv_draw_vector_dsc_set_fill_color(dsc, ui_color(0xdfe6ffu));
            lv_draw_vector_dsc_set_fill_opa(dsc, lopa);
            lv_draw_vector_dsc_add_path(dsc, lp);
            lv_vector_path_delete(lp);
        }
    }

    /* Night dim overlay */
    if (ctx->night) {
        lv_vector_path_t *np = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_LOW);
        lv_vector_path_append_rectangle(np, x1, y1, w, h, r, r);
        lv_draw_vector_dsc_set_fill_color(dsc, ui_color(UI_COL_SCRIM));
        lv_draw_vector_dsc_set_fill_opa(dsc, 56);
        lv_draw_vector_dsc_add_path(dsc, np);
        lv_vector_path_delete(np);
    }

    lv_draw_vector(dsc);
    lv_draw_vector_dsc_delete(dsc);
}

void ui_attach_weather_sky(lv_obj_t *obj, float radius_logical) {
    weather_sky_ctx_t *ctx = (weather_sky_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return;
    }
    ctx->radius_logical = radius_logical;
    ctx->sky_top = 0x3b82e0u;
    ctx->sky_bottom = 0x173a72u;
    lv_obj_add_event_cb(obj, draw_weather_sky_cb, LV_EVENT_DRAW_MAIN, ctx);
    lv_obj_add_event_cb(obj, free_sky_on_delete, LV_EVENT_DELETE, ctx);
}

void ui_weather_sky_update(lv_obj_t *obj, ui_weather_scene_t scene, bool night,
                           ui_rgb_t sky_top, ui_rgb_t sky_bottom) {
    weather_sky_ctx_t *ctx = (weather_sky_ctx_t *)ui_find_event_ctx(obj, draw_weather_sky_cb);
    if (!ctx) {
        return;
    }
    if (ctx->scene == scene && ctx->night == night &&
        ctx->sky_top == sky_top && ctx->sky_bottom == sky_bottom) {
        return;
    }
    ctx->scene = scene;
    ctx->night = night;
    ctx->sky_top = sky_top;
    ctx->sky_bottom = sky_bottom;
    lv_obj_invalidate(obj);
}
