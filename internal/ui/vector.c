#include "ui_internal.h"

#include <math.h>
#include <stdlib.h>
#include <string.h>

#ifndef M_PI
#define M_PI 3.14159265358979323846
#endif

static void free_ctx_on_delete(lv_event_t *e) {
    free(lv_event_get_user_data(e));
}

typedef void (*vector_paint_fn_t)(lv_layer_t *layer, float x0, float y0, float w, float h, void *user);

static void render_to_argb_buf(lv_draw_buf_t *buf, vector_paint_fn_t paint, void *user) {
    lv_obj_t *scr = lv_screen_active();
    if (!buf || !scr || !paint) {
        return;
    }
    buf->header.cf = LV_COLOR_FORMAT_ARGB8888;
    lv_draw_buf_clear(buf, NULL);
    lv_obj_t *tmp = lv_canvas_create(scr);
    if (!tmp) {
        return;
    }
    lv_obj_set_hidden(tmp, true);
    lv_obj_set_ignore_layout(tmp, true);
    lv_canvas_set_draw_buf(tmp, buf);

    lv_layer_t layer;
    lv_canvas_init_layer(tmp, &layer);
    paint(&layer, 0.0f, 0.0f, (float)buf->header.w, (float)buf->header.h, user);
    lv_canvas_finish_layer(tmp, &layer);
    lv_obj_delete(tmp);
    /* ThorVG outputs premultiplied ARGB8888; tag the buffer so LVGL does not premultiply twice. */
    buf->header.cf = LV_COLOR_FORMAT_ARGB8888_PREMULTIPLIED;
}

static void refresh_argb_cache(lv_draw_buf_t **slot, lv_obj_t *obj, bool active,
                               vector_paint_fn_t paint, void *user) {
    int32_t w = 0;
    int32_t h = 0;
    if (active) {
        lv_obj_update_layout(obj);
        w = lv_obj_get_width(obj);
        h = lv_obj_get_height(obj);
    }
    if (!active || w <= 0 || h <= 0) {
        if (*slot) {
            lv_draw_buf_destroy(*slot);
            *slot = NULL;
        }
        return;
    }
    if (!*slot || (int32_t)(*slot)->header.w != w || (int32_t)(*slot)->header.h != h) {
        if (*slot) {
            lv_draw_buf_destroy(*slot);
        }
        *slot = lv_draw_buf_create((uint32_t)w, (uint32_t)h, LV_COLOR_FORMAT_ARGB8888, LV_STRIDE_AUTO);
        if (!*slot) {
            return;
        }
    }
    render_to_argb_buf(*slot, paint, user);
}

static bool cached_buf_matches(lv_draw_buf_t *buf, lv_obj_t *obj, bool active) {
    if (!active) {
        return buf == NULL;
    }
    lv_obj_update_layout(obj);
    int32_t w = lv_obj_get_width(obj);
    int32_t h = lv_obj_get_height(obj);
    if (w <= 0 || h <= 0) {
        return buf == NULL;
    }
    return buf != NULL && (int32_t)buf->header.w == w && (int32_t)buf->header.h == h;
}

static bool blit_cached_buf(lv_layer_t *layer, const lv_area_t *a, lv_draw_buf_t *buf) {
    if (!buf) {
        return false;
    }
    int32_t w = a->x2 - a->x1 + 1;
    int32_t h = a->y2 - a->y1 + 1;
    if ((int32_t)buf->header.w != w || (int32_t)buf->header.h != h) {
        return false;
    }
    lv_draw_image_dsc_t img;
    lv_draw_image_dsc_init(&img);
    img.src = buf;
    lv_draw_image(layer, &img, a);
    return true;
}

/* ---------- 2. Fritsch-Carlson Monotone Cubic Bezier Curve ---------- */

typedef struct {
    float start_x;
    float start_y;
    ui_cubic_seg_t *segs;
    int32_t seg_count;
    ui_curve_style_t style;
    lv_draw_buf_t *buf;
} curve_ctx_t;

static void curve_delete_cb(lv_event_t *e) {
    curve_ctx_t *ctx = (curve_ctx_t *)lv_event_get_user_data(e);
    if (ctx) {
        if (ctx->buf) {
            lv_draw_buf_destroy(ctx->buf);
        }
        free(ctx->segs);
        free(ctx);
    }
}

static void paint_curve_into(lv_layer_t *layer, float ax, float ay, float aw, float ah, void *user) {
    curve_ctx_t *ctx = (curve_ctx_t *)user;
    if (!ctx || ctx->seg_count <= 0 || !ctx->segs) {
        return;
    }
    float sc = ui_scale();
    float pad_x = ctx->style.draw_now_dot ? 5.5f * sc : 0.0f;
    float x0 = ax + pad_x;
    float y0 = ay;
    float w = aw - 2.0f * pad_x;
    float h = ah;
    if (w <= 1.0f || h <= 1.0f) {
        return;
    }

    lv_fpoint_t p_start = { x0 + ctx->start_x * w, y0 + ctx->start_y * h };
    lv_fpoint_t base_l = { p_start.x, y0 + h };
    lv_fpoint_t p_end = {
        x0 + ctx->segs[ctx->seg_count - 1].x * w,
        y0 + ctx->segs[ctx->seg_count - 1].y * h,
    };
    lv_fpoint_t base_r = { p_end.x, y0 + h };

    lv_vector_path_t *area = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
    lv_vector_path_t *line = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
    lv_vector_path_move_to(area, &base_l);
    lv_vector_path_line_to(area, &p_start);
    lv_vector_path_move_to(line, &p_start);

    for (int32_t i = 0; i < ctx->seg_count; i++) {
        const ui_cubic_seg_t *s = &ctx->segs[i];
        lv_fpoint_t c1 = { x0 + s->c1x * w, y0 + s->c1y * h };
        lv_fpoint_t c2 = { x0 + s->c2x * w, y0 + s->c2y * h };
        lv_fpoint_t ep = { x0 + s->x * w,   y0 + s->y * h };
        lv_vector_path_cubic_to(area, &c1, &c2, &ep);
        lv_vector_path_cubic_to(line, &c1, &c2, &ep);
    }
    lv_vector_path_line_to(area, &base_r);
    lv_vector_path_close(area);

    lv_draw_vector_dsc_t *dsc = lv_draw_vector_dsc_create(layer);

    if (ctx->style.fill_opa > 0) {
        lv_grad_stop_t astops[2] = {
            { .color = ui_color(ctx->style.fill_col), .opa = ctx->style.fill_opa, .frac = 0 },
            { .color = ui_color(ctx->style.fill_col), .opa = 0,                   .frac = 255 },
        };
        lv_draw_vector_dsc_set_fill_opa(dsc, LV_OPA_COVER);
        lv_draw_vector_dsc_set_fill_linear_gradient(dsc, x0, y0, x0, y0 + h);
        lv_draw_vector_dsc_set_fill_gradient_color_stops(dsc, astops, 2);
        lv_draw_vector_dsc_set_stroke_opa(dsc, LV_OPA_TRANSP);
        lv_draw_vector_dsc_add_path(dsc, area);
    }

    float sw = ctx->style.stroke_width_logical > 0.0f ? ctx->style.stroke_width_logical : 2.0f;
    lv_grad_stop_t sstops[2] = {
        { .color = ui_color(ctx->style.stroke_a), .opa = LV_OPA_COVER, .frac = 0 },
        { .color = ui_color(ctx->style.stroke_b), .opa = LV_OPA_COVER, .frac = 255 },
    };
    lv_draw_vector_dsc_set_fill_opa(dsc, LV_OPA_TRANSP);
    lv_draw_vector_dsc_set_stroke_opa(dsc, LV_OPA_COVER);
    lv_draw_vector_dsc_set_stroke_width(dsc, sw * sc);
    lv_draw_vector_dsc_set_stroke_cap(dsc, LV_VECTOR_STROKE_CAP_ROUND);
    lv_draw_vector_dsc_set_stroke_join(dsc, LV_VECTOR_STROKE_JOIN_ROUND);
    lv_draw_vector_dsc_set_stroke_linear_gradient(dsc, x0, y0, x0 + w, y0);
    lv_draw_vector_dsc_set_stroke_gradient_color_stops(dsc, sstops, 2);
    lv_draw_vector_dsc_add_path(dsc, line);
    lv_draw_vector(dsc);

    if (ctx->style.draw_now_dot) {
        lv_draw_vector_dsc_t *hdsc = lv_draw_vector_dsc_create(layer);
        lv_draw_vector_dsc_set_stroke_opa(hdsc, LV_OPA_TRANSP);
        lv_draw_vector_dsc_set_stroke_width(hdsc, 0);

        lv_vector_path_t *halo = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
        float hr = 15.0f * sc;
        lv_vector_path_append_circle(halo, &p_start, hr, hr);
        lv_grad_stop_t hstops[2] = {
            { .color = ui_color(0xffd36au), .opa = 166, .frac = 0 },
            { .color = ui_color(0xffd36au), .opa = 0,   .frac = 179 },
        };
        lv_draw_vector_dsc_set_fill_opa(hdsc, LV_OPA_COVER);
        lv_draw_vector_dsc_set_fill_radial_gradient(hdsc, p_start.x, p_start.y, hr);
        lv_draw_vector_dsc_set_fill_gradient_color_stops(hdsc, hstops, 2);
        lv_draw_vector_dsc_add_path(hdsc, halo);

        lv_vector_path_t *dot = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
        float dr = 5.0f * sc;
        lv_vector_path_append_circle(dot, &p_start, dr, dr);
        lv_draw_vector_dsc_set_fill_color(hdsc, ui_color(UI_COL_BRIGHT));
        lv_draw_vector_dsc_set_fill_opa(hdsc, LV_OPA_COVER);
        lv_draw_vector_dsc_add_path(hdsc, dot);

        lv_draw_vector(hdsc);
        lv_vector_path_delete(dot);
        lv_vector_path_delete(halo);
        lv_draw_vector_dsc_delete(hdsc);
    }

    lv_vector_path_delete(line);
    lv_vector_path_delete(area);
    lv_draw_vector_dsc_delete(dsc);
}

static void draw_curve_cb(lv_event_t *e) {
    curve_ctx_t *ctx = (curve_ctx_t *)lv_event_get_user_data(e);
    if (!ctx || ctx->seg_count <= 0 || !ctx->segs) {
        return;
    }
    lv_obj_t *obj = lv_event_get_target_obj(e);
    lv_layer_t *layer = lv_event_get_layer(e);
    lv_area_t a;
    lv_obj_get_coords(obj, &a);
    if (blit_cached_buf(layer, &a, ctx->buf)) {
        return;
    }
    paint_curve_into(layer, (float)a.x1, (float)a.y1,
                     (float)(a.x2 - a.x1 + 1), (float)(a.y2 - a.y1 + 1), ctx);
}

void ui_attach_curve(lv_obj_t *obj, const ui_curve_style_t *style) {
    curve_ctx_t *ctx = (curve_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return;
    }
    if (style) {
        ctx->style = *style;
    }
    lv_obj_add_event_cb(obj, draw_curve_cb, LV_EVENT_DRAW_MAIN, ctx);
    lv_obj_add_event_cb(obj, curve_delete_cb, LV_EVENT_DELETE, ctx);
}

static bool curve_style_eq(const ui_curve_style_t *a, const ui_curve_style_t *b) {
    return a->stroke_a == b->stroke_a && a->stroke_b == b->stroke_b &&
           a->fill_col == b->fill_col && a->fill_opa == b->fill_opa &&
           a->stroke_width_logical == b->stroke_width_logical &&
           a->draw_now_dot == b->draw_now_dot;
}

void ui_curve_update(lv_obj_t *obj, const ui_curve_t *curve, const ui_curve_style_t *style) {
    curve_ctx_t *ctx = (curve_ctx_t *)ui_find_event_ctx(obj, draw_curve_cb);
    if (!ctx) {
        return;
    }
    bool style_same = !style || curve_style_eq(&ctx->style, style);
    int32_t new_cnt = (curve && curve->segs && curve->seg_count > 0) ? curve->seg_count : 0;
    size_t bytes = (size_t)new_cnt * sizeof(ui_cubic_seg_t);
    bool data_same = (new_cnt == ctx->seg_count) &&
                     (new_cnt == 0 ||
                      (ctx->start_x == curve->start_x && ctx->start_y == curve->start_y &&
                       ctx->segs && memcmp(ctx->segs, curve->segs, bytes) == 0));
    if (style_same && data_same && cached_buf_matches(ctx->buf, obj, new_cnt > 0)) {
        return;
    }
    if (style) {
        ctx->style = *style;
    }
    if (!data_same) {
        free(ctx->segs);
        ctx->segs = NULL;
        ctx->seg_count = 0;
        if (new_cnt > 0) {
            ctx->segs = (ui_cubic_seg_t *)malloc(bytes);
            if (ctx->segs) {
                memcpy(ctx->segs, curve->segs, bytes);
                ctx->seg_count = new_cnt;
                ctx->start_x = curve->start_x;
                ctx->start_y = curve->start_y;
            }
        }
    }
    refresh_argb_cache(&ctx->buf, obj, ctx->seg_count > 0 && ctx->segs != NULL, paint_curve_into, ctx);
    lv_obj_invalidate(obj);
}

/* ---------- 3. Analog Clock Dial, Ticks & Hands ---------- */

typedef struct {
    ui_clock_ticks_t ticks;
    bool border;
    bool seconds;
    int hour;
    int minute;
    int second;
} analog_clock_ctx_t;

static void draw_analog_clock_cb(lv_event_t *e) {
    analog_clock_ctx_t *ctx = (analog_clock_ctx_t *)lv_event_get_user_data(e);
    if (!ctx) {
        return;
    }
    lv_obj_t *obj = lv_event_get_target_obj(e);
    lv_layer_t *layer = lv_event_get_layer(e);
    lv_area_t a;
    lv_obj_get_coords(obj, &a);
    float sc = ui_scale();
    float w = (float)(a.x2 - a.x1 + 1);
    float h = (float)(a.y2 - a.y1 + 1);
    float rad = fminf(w, h) * 0.5f;
    float cx = (float)(a.x1 + a.x2) * 0.5f;
    float cy = (float)(a.y1 + a.y2) * 0.5f;
    lv_fpoint_t ctr = { cx, cy };

    lv_draw_vector_dsc_t *dsc = lv_draw_vector_dsc_create(layer);

    lv_vector_path_t *dial = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
    lv_vector_path_append_circle(dial, &ctr, rad - sc, rad - sc);
    lv_draw_vector_dsc_set_fill_color(dsc, ui_color(UI_COL_BRIGHT));
    lv_draw_vector_dsc_set_fill_opa(dsc, 0x08);
    if (ctx->border) {
        lv_draw_vector_dsc_set_stroke_color(dsc, ui_color(UI_COL_BRIGHT));
        lv_draw_vector_dsc_set_stroke_opa(dsc, 0x30);
        lv_draw_vector_dsc_set_stroke_width(dsc, 2.0f * sc);
    } else {
        lv_draw_vector_dsc_set_stroke_opa(dsc, LV_OPA_TRANSP);
    }
    lv_draw_vector_dsc_add_path(dsc, dial);
    lv_vector_path_delete(dial);

    int marks = ctx->ticks == UI_TICKS_MINUTE ? 60 :
                ctx->ticks == UI_TICKS_HOUR ? 12 :
                ctx->ticks == UI_TICKS_QUARTER ? 4 : 0;
    if (marks > 0) {
        lv_vector_path_t *major_p = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
        lv_vector_path_t *minor_p = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
        bool has_minor = false;
        for (int i = 0; i < marks; i++) {
            bool major = (marks != 60) || ((i % 5) == 0);
            float ang = (float)i * (2.0f * (float)M_PI / (float)marks) - (float)M_PI * 0.5f;
            lv_fpoint_t pt = { cx + cosf(ang) * (rad * 0.84f), cy + sinf(ang) * (rad * 0.84f) };
            if (major) {
                lv_vector_path_append_circle(major_p, &pt, 2.5f * sc, 2.5f * sc);
            } else {
                lv_vector_path_append_circle(minor_p, &pt, 1.25f * sc, 1.25f * sc);
                has_minor = true;
            }
        }
        lv_draw_vector_dsc_set_stroke_opa(dsc, LV_OPA_TRANSP);
        lv_draw_vector_dsc_set_fill_color(dsc, ui_color(UI_COL_BRIGHT));
        lv_draw_vector_dsc_set_fill_opa(dsc, 0xb0);
        lv_draw_vector_dsc_add_path(dsc, major_p);
        if (has_minor) {
            lv_draw_vector_dsc_set_fill_opa(dsc, 0x50);
            lv_draw_vector_dsc_add_path(dsc, minor_p);
        }
        lv_vector_path_delete(major_p);
        lv_vector_path_delete(minor_p);
    }

    float h_ang = (((float)(ctx->hour % 12) + (float)ctx->minute / 60.0f) / 12.0f) * 2.0f * (float)M_PI - (float)M_PI * 0.5f;
    lv_fpoint_t h_end = { cx + cosf(h_ang) * (rad * 0.50f), cy + sinf(h_ang) * (rad * 0.50f) };
    lv_vector_path_t *hp = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
    lv_vector_path_move_to(hp, &ctr);
    lv_vector_path_line_to(hp, &h_end);
    lv_draw_vector_dsc_set_fill_opa(dsc, LV_OPA_TRANSP);
    lv_draw_vector_dsc_set_stroke_color(dsc, ui_color(UI_COL_TEXT));
    lv_draw_vector_dsc_set_stroke_opa(dsc, LV_OPA_COVER);
    lv_draw_vector_dsc_set_stroke_width(dsc, 5.0f * sc);
    lv_draw_vector_dsc_set_stroke_cap(dsc, LV_VECTOR_STROKE_CAP_ROUND);
    lv_draw_vector_dsc_add_path(dsc, hp);
    lv_vector_path_delete(hp);

    float m_ang = ((float)ctx->minute / 60.0f) * 2.0f * (float)M_PI - (float)M_PI * 0.5f;
    lv_fpoint_t m_end = { cx + cosf(m_ang) * (rad * 0.72f), cy + sinf(m_ang) * (rad * 0.72f) };
    lv_vector_path_t *mp = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
    lv_vector_path_move_to(mp, &ctr);
    lv_vector_path_line_to(mp, &m_end);
    lv_draw_vector_dsc_set_stroke_width(dsc, 3.5f * sc);
    lv_draw_vector_dsc_add_path(dsc, mp);
    lv_vector_path_delete(mp);

    if (ctx->seconds) {
        float s_ang = ((float)ctx->second / 60.0f) * 2.0f * (float)M_PI - (float)M_PI * 0.5f;
        lv_fpoint_t s_end = { cx + cosf(s_ang) * (rad * 0.80f), cy + sinf(s_ang) * (rad * 0.80f) };
        lv_vector_path_t *sp = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
        lv_vector_path_move_to(sp, &ctr);
        lv_vector_path_line_to(sp, &s_end);
        lv_draw_vector_dsc_set_stroke_color(dsc, ui_color(UI_COL_WARN));
        lv_draw_vector_dsc_set_stroke_width(dsc, 1.5f * sc);
        lv_draw_vector_dsc_add_path(dsc, sp);
        lv_vector_path_delete(sp);
    }

    lv_vector_path_t *hub = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
    lv_vector_path_append_circle(hub, &ctr, 4.0f * sc, 4.0f * sc);
    lv_draw_vector_dsc_set_stroke_opa(dsc, LV_OPA_TRANSP);
    lv_draw_vector_dsc_set_fill_color(dsc, ui_color(ctx->seconds ? UI_COL_WARN : UI_COL_TEXT));
    lv_draw_vector_dsc_set_fill_opa(dsc, LV_OPA_COVER);
    lv_draw_vector_dsc_add_path(dsc, hub);
    lv_vector_path_delete(hub);

    lv_draw_vector(dsc);
    lv_draw_vector_dsc_delete(dsc);
}

void ui_attach_analog_clock(lv_obj_t *obj) {
    analog_clock_ctx_t *ctx = (analog_clock_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return;
    }
    lv_obj_add_event_cb(obj, draw_analog_clock_cb, LV_EVENT_DRAW_MAIN, ctx);
    lv_obj_add_event_cb(obj, free_ctx_on_delete, LV_EVENT_DELETE, ctx);
}

void ui_analog_clock_update(lv_obj_t *obj, ui_clock_ticks_t ticks, bool border,
                            bool seconds, int hour, int minute, int second) {
    analog_clock_ctx_t *ctx = (analog_clock_ctx_t *)ui_find_event_ctx(obj, draw_analog_clock_cb);
    if (!ctx) {
        return;
    }
    if (ctx->ticks == ticks && ctx->border == border && ctx->seconds == seconds &&
        ctx->hour == hour && ctx->minute == minute && (!seconds || ctx->second == second)) {
        return;
    }
    ctx->ticks = ticks;
    ctx->border = border;
    ctx->seconds = seconds;
    ctx->hour = hour;
    ctx->minute = minute;
    ctx->second = second;
    lv_obj_invalidate(obj);
}

/* ---------- 4. Tile Radial / Linear Glow ---------- */

typedef struct {
    bool active;
    ui_rgb_t color;
    uint8_t opa;
    bool radial;
    float cx_frac;
    float cy_frac;
    float r_frac;
    float radius_logical;
    lv_draw_buf_t *buf;
} tile_glow_ctx_t;

static void tile_glow_delete_cb(lv_event_t *e) {
    tile_glow_ctx_t *ctx = (tile_glow_ctx_t *)lv_event_get_user_data(e);
    if (ctx) {
        if (ctx->buf) {
            lv_draw_buf_destroy(ctx->buf);
        }
        free(ctx);
    }
}

static void paint_tile_glow_into(lv_layer_t *layer, float x1, float y1, float w, float h, void *user) {
    tile_glow_ctx_t *ctx = (tile_glow_ctx_t *)user;
    if (!ctx || !ctx->active || ctx->opa == 0) {
        return;
    }
    float sc = ui_scale();
    float r = ctx->radius_logical * sc;

    lv_draw_vector_dsc_t *dsc = lv_draw_vector_dsc_create(layer);
    lv_vector_path_t *box = lv_vector_path_create(LV_VECTOR_PATH_QUALITY_HIGH);
    lv_vector_path_append_rectangle(box, x1, y1, w, h, r, r);

    lv_grad_stop_t stops[2] = {
        { .color = ui_color(ctx->color), .opa = ctx->opa, .frac = 0 },
        { .color = ui_color(ctx->color), .opa = 0,        .frac = 255 },
    };
    lv_draw_vector_dsc_set_fill_opa(dsc, LV_OPA_COVER);
    if (ctx->radial) {
        float cx = x1 + w * ctx->cx_frac;
        float cy = y1 + h * ctx->cy_frac;
        float rad = fmaxf(w, h) * ctx->r_frac;
        lv_draw_vector_dsc_set_fill_radial_gradient(dsc, cx, cy, rad);
    } else {
        lv_draw_vector_dsc_set_fill_linear_gradient(dsc, x1, y1, x1 + w, y1 + h);
    }
    lv_draw_vector_dsc_set_fill_gradient_color_stops(dsc, stops, 2);
    lv_draw_vector_dsc_set_stroke_opa(dsc, LV_OPA_TRANSP);
    lv_draw_vector_dsc_add_path(dsc, box);
    lv_draw_vector(dsc);

    lv_vector_path_delete(box);
    lv_draw_vector_dsc_delete(dsc);
}

static void draw_tile_glow_cb(lv_event_t *e) {
    tile_glow_ctx_t *ctx = (tile_glow_ctx_t *)lv_event_get_user_data(e);
    if (!ctx || !ctx->active || ctx->opa == 0) {
        return;
    }
    lv_obj_t *obj = lv_event_get_target_obj(e);
    lv_layer_t *layer = lv_event_get_layer(e);
    lv_area_t a;
    lv_obj_get_coords(obj, &a);
    if (blit_cached_buf(layer, &a, ctx->buf)) {
        return;
    }
    paint_tile_glow_into(layer, (float)a.x1, (float)a.y1,
                         (float)(a.x2 - a.x1 + 1), (float)(a.y2 - a.y1 + 1), ctx);
}

void ui_attach_tile_glow(lv_obj_t *obj) {
    tile_glow_ctx_t *ctx = (tile_glow_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return;
    }
    ctx->radius_logical = UI_RADIUS_LOGICAL;
    lv_obj_add_event_cb(obj, draw_tile_glow_cb, LV_EVENT_DRAW_MAIN_BEGIN, ctx);
    lv_obj_add_event_cb(obj, tile_glow_delete_cb, LV_EVENT_DELETE, ctx);
}

void ui_tile_glow_update(lv_obj_t *obj, bool active, ui_rgb_t color, uint8_t opa,
                         bool radial, float cx_frac, float cy_frac, float r_frac,
                         float radius_logical) {
    tile_glow_ctx_t *ctx = (tile_glow_ctx_t *)ui_find_event_ctx(obj, draw_tile_glow_cb);
    if (!ctx) {
        return;
    }
    if (ctx->active == active && ctx->color == color && ctx->opa == opa &&
        ctx->radial == radial && ctx->cx_frac == cx_frac && ctx->cy_frac == cy_frac &&
        ctx->r_frac == r_frac && ctx->radius_logical == radius_logical &&
        cached_buf_matches(ctx->buf, obj, active && opa > 0)) {
        return;
    }
    ctx->active = active;
    ctx->color = color;
    ctx->opa = opa;
    ctx->radial = radial;
    ctx->cx_frac = cx_frac;
    ctx->cy_frac = cy_frac;
    ctx->r_frac = r_frac;
    ctx->radius_logical = radius_logical;
    refresh_argb_cache(&ctx->buf, obj, ctx->active && ctx->opa > 0, paint_tile_glow_into, ctx);
    lv_obj_invalidate(obj);
}
