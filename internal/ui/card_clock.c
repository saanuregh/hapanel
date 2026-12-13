#include "ui_internal.h"

#include <math.h>
#include <stdio.h>
#include <stdlib.h>

typedef struct {
    int32_t width;
    bool analog;
    ui_clock_size_t size;
    bool seconds;
    bool twelve_hour;
    bool background;
    ui_clock_ticks_t ticks;
    bool border;
    float digits_logical;

    lv_obj_t *root;
    lv_obj_t *title_lbl;
    lv_obj_t *digital_row;
    lv_obj_t *time_lbl;
    lv_obj_t *side_col;
    lv_obj_t *ampm_lbl;
    lv_obj_t *sec_lbl;
    lv_obj_t *analog_row;
    lv_obj_t *face_obj;
    lv_obj_t *date_lbl;
} clock_ctx_t;

static void clock_delete_cb(lv_event_t *e) {
    free(lv_event_get_user_data(e));
}

static lv_obj_t *make_box(lv_obj_t *parent) {
    lv_obj_t *box = lv_obj_create(parent);
    lv_obj_remove_style_all(box);
    lv_obj_set_clickable(box, false);
    ui_set_scrollable(box, false);
    return box;
}

static float compute_digits_logical(const clock_ctx_t *ctx, const char *sample) {
    float sc = ui_scale();
    float asked = ctx->size == UI_CLOCK_LARGE ? 84.0f :
                  ctx->size == UI_CLOCK_MEDIUM ? 64.0f : 44.0f;

    const lv_font_t *ref = ui_fonts()->display_sb; /* 46px 600 */
    lv_point_t sz = { 0, 0 };
    if (ref) {
        lv_text_get_size(&sz, sample, ref, -ui_S(sc, 1.0f), 0, LV_COORD_MAX, LV_TEXT_FLAG_NONE);
    }
    float span = (ref && sz.x > 0) ? ((float)sz.x / (46.0f * sc)) : 2.6f;
    if (ctx->seconds || ctx->twelve_hour) {
        span += 0.62f;
    }
    float avail = (float)(ctx->width - ui_S(sc, 32.0f));
    if (avail < 20.0f) avail = 20.0f;

    float fit = avail / (span * sc);
    float d = fminf(asked, fit);
    if (d < 12.0f) d = 12.0f;
    /* Snap to 2px steps to keep the FreeType font cache compact. */
    d = floorf(d * 0.5f) * 2.0f;
    if (d < 12.0f) d = 12.0f;
    return d;
}

static void apply_digital_fonts(clock_ctx_t *ctx, const char *sample) {
    float sc = ui_scale();
    float d = compute_digits_logical(ctx, sample);
    if (fabsf(d - ctx->digits_logical) < 0.5f && ctx->digits_logical > 0.0f) {
        return;
    }
    ctx->digits_logical = d;

    lv_font_t *f_main = ui_font_inter(d, 600);
    if (f_main) {
        lv_obj_set_style_text_font(ctx->time_lbl, f_main, 0);
    }
    lv_obj_set_style_pad_bottom(ctx->side_col, ui_S(sc, d * 0.16f), 0);

    if (ctx->twelve_hour) {
        lv_font_t *f_ap = ui_font_inter(fmaxf(10.0f, d * 0.30f), 700);
        if (f_ap) {
            lv_obj_set_style_text_font(ctx->ampm_lbl, f_ap, 0);
        }
    }
    if (ctx->seconds) {
        lv_font_t *f_sec = ui_font_inter(fmaxf(10.0f, d * 0.42f), 600);
        if (f_sec) {
            lv_obj_set_style_text_font(ctx->sec_lbl, f_sec, 0);
        }
        lv_obj_set_width(ctx->sec_lbl, ui_S(sc, d * 0.62f));
    }
}

static void update_clock_time(clock_ctx_t *ctx, int hour, int minute, int second) {
    if (ctx->analog) {
        ui_analog_clock_update(ctx->face_obj, ctx->ticks, ctx->border,
                               ctx->seconds, hour, minute, second);
        return;
    }

    char tbuf[16];
    if (ctx->twelve_hour) {
        int h12 = (hour + 11) % 12 + 1;
        snprintf(tbuf, sizeof(tbuf), "%d:%02d", h12, minute);
    } else {
        snprintf(tbuf, sizeof(tbuf), "%02d:%02d", hour, minute);
    }
    apply_digital_fonts(ctx, tbuf);
    ui_set_label_text(ctx->time_lbl, tbuf);

    if (ctx->twelve_hour) {
        ui_set_label_text(ctx->ampm_lbl, hour < 12 ? "AM" : "PM");
    }
    if (ctx->seconds) {
        char sbuf[8];
        snprintf(sbuf, sizeof(sbuf), "%02d", second);
        ui_set_label_text(ctx->sec_lbl, sbuf);
    }
}

static void apply_clock_config(clock_ctx_t *ctx, const ui_clock_t *c) {
    float sc = ui_scale();
    ctx->analog = c->analog;
    ctx->size = c->size;
    ctx->seconds = c->seconds;
    ctx->twelve_hour = c->twelve_hour;
    ctx->background = c->background;
    ctx->ticks = c->ticks;
    ctx->border = c->border;
    ctx->digits_logical = 0.0f;

    lv_obj_set_style_bg_opa(ctx->root, c->background ? UI_OPA_CARD : LV_OPA_TRANSP, 0);
    lv_obj_set_style_border_opa(ctx->root, c->background ? UI_OPA_BORDER : LV_OPA_TRANSP, 0);

    bool has_title = c->title && c->title[0] != '\0';
    lv_obj_set_style_pad_top(ctx->root, ui_S(sc, has_title ? 10.0f : 14.0f), 0);
    lv_obj_set_hidden(ctx->title_lbl, !has_title);
    if (has_title) {
        ui_set_label_text(ctx->title_lbl, c->title);
    }

    lv_obj_set_hidden(ctx->digital_row, c->analog);
    lv_obj_set_hidden(ctx->analog_row, !c->analog);

    if (c->analog) {
        float face_log = c->size == UI_CLOCK_LARGE ? 200.0f :
                         c->size == UI_CLOCK_MEDIUM ? 150.0f : 110.0f;
        int32_t face_px = ui_S(sc, face_log);
        int32_t max_px = ctx->width - ui_S(sc, 28.0f);
        if (max_px > 20 && face_px > max_px) {
            face_px = max_px;
        }
        lv_obj_set_size(ctx->face_obj, face_px, face_px);
    } else {
        bool has_side = c->seconds || c->twelve_hour;
        lv_obj_set_hidden(ctx->side_col, !has_side);
        lv_obj_set_hidden(ctx->ampm_lbl, !c->twelve_hour);
        lv_obj_set_hidden(ctx->sec_lbl, !c->seconds);
    }

    bool has_date = c->date && c->date[0] != '\0';
    lv_obj_set_hidden(ctx->date_lbl, !has_date);
    if (has_date) {
        ui_set_label_text(ctx->date_lbl, c->date);
    }

    int h = 0, m = 0, s = 0;
    ui_clock_current(&h, &m, &s);
    update_clock_time(ctx, h, m, s);
}

lv_obj_t *ui_card_clock_create(lv_obj_t *parent, int page, int section, int card,
                               int32_t width, const ui_clock_t *c) {
    (void)page;
    (void)section;
    (void)card;
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t pad = ui_S(sc, 14.0f);
    int32_t inner_w = width - 2 * pad;
    if (inner_w < 20) inner_w = 20;

    lv_obj_t *obj = ui_make_card(parent, width, LV_SIZE_CONTENT);
    lv_obj_set_clickable(obj, false);
    lv_obj_set_style_pad_all(obj, pad, 0);
    lv_obj_set_style_pad_row(obj, ui_S(sc, 4.0f), 0);
    lv_obj_set_layout(obj, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(obj, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_flex_align(obj, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);

    clock_ctx_t *ctx = (clock_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return obj;
    }
    ctx->width = width;
    ctx->root = obj;

    ctx->title_lbl = ui_make_label(obj, "", f->label_sb, UI_COL_MUTED);
    lv_obj_set_width(ctx->title_lbl, inner_w);

    ctx->digital_row = make_box(obj);
    lv_obj_set_size(ctx->digital_row, inner_w, LV_SIZE_CONTENT);
    lv_obj_set_layout(ctx->digital_row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(ctx->digital_row, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(ctx->digital_row, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_END,
                          LV_FLEX_ALIGN_END);
    lv_obj_set_style_pad_column(ctx->digital_row, ui_S(sc, 4.0f), 0);

    ctx->time_lbl = ui_make_label(ctx->digital_row, "", f->display_sb, UI_COL_TEXT);
    lv_obj_set_style_text_letter_space(ctx->time_lbl, -ui_S(sc, 1.0f), 0);

    ctx->side_col = make_box(ctx->digital_row);
    lv_obj_set_size(ctx->side_col, LV_SIZE_CONTENT, LV_SIZE_CONTENT);
    lv_obj_set_layout(ctx->side_col, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(ctx->side_col, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_flex_align(ctx->side_col, LV_FLEX_ALIGN_END, LV_FLEX_ALIGN_START,
                          LV_FLEX_ALIGN_START);

    ctx->ampm_lbl = ui_make_label(ctx->side_col, "", f->label_sb, UI_COL_MUTED);
    ctx->sec_lbl = ui_make_label(ctx->side_col, "", f->value_sb, UI_COL_MUTED);

    ctx->analog_row = make_box(obj);
    lv_obj_set_size(ctx->analog_row, inner_w, LV_SIZE_CONTENT);
    lv_obj_set_layout(ctx->analog_row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(ctx->analog_row, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(ctx->analog_row, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER,
                          LV_FLEX_ALIGN_CENTER);

    ctx->face_obj = make_box(ctx->analog_row);
    lv_obj_set_size(ctx->face_obj, ui_S(sc, 110.0f), ui_S(sc, 110.0f));
    ui_attach_analog_clock(ctx->face_obj);

    ctx->date_lbl = ui_make_label(obj, "", f->body_sb, UI_COL_MUTED);
    lv_obj_set_width(ctx->date_lbl, inner_w);
    lv_obj_set_style_text_align(ctx->date_lbl, LV_TEXT_ALIGN_CENTER, 0);

    lv_obj_set_user_data(obj, ctx);
    lv_obj_add_event_cb(obj, clock_delete_cb, LV_EVENT_DELETE, ctx);
    ui_clock_register(obj);

    if (c) {
        apply_clock_config(ctx, c);
    } else {
        ui_clock_t def = { .background = true };
        apply_clock_config(ctx, &def);
    }
    return obj;
}

void ui_card_clock_update(lv_obj_t *obj, const ui_clock_t *c) {
    if (!obj || !c) {
        return;
    }
    clock_ctx_t *ctx = (clock_ctx_t *)lv_obj_get_user_data(obj);
    if (ctx) {
        apply_clock_config(ctx, c);
    }
}

void ui_card_clock_tick(lv_obj_t *obj, int hour, int minute, int second) {
    if (!obj) {
        return;
    }
    clock_ctx_t *ctx = (clock_ctx_t *)lv_obj_get_user_data(obj);
    if (ctx) {
        update_clock_time(ctx, hour, minute, second);
    }
}
