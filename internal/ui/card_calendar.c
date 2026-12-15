#include "ui_internal.h"

#include <stdio.h>
#include <stdlib.h>

#define MDI_CALENDAR   "\xF3\xB0\xB8\x97" /* U+F0E17 */
#define MDI_CHEV_LEFT  "\xF3\xB0\x85\x81" /* U+F0141 */
#define MDI_CHEV_RIGHT "\xF3\xB0\x85\x82" /* U+F0142 */

#define CAL_MAX_CELLS  42

typedef struct cal_ctx cal_ctx_t;

typedef struct {
    cal_ctx_t *cal;
    int index;
    lv_obj_t *cell;
    lv_obj_t *circle;
    lv_obj_t *num_lbl;
    lv_obj_t *dots_row;
} cal_cell_t;

struct cal_ctx {
    int page;
    int section;
    int card;
    int32_t inner_w;

    lv_obj_t *month_lbl;
    lv_obj_t *grid;
    cal_cell_t cells[CAL_MAX_CELLS];

    lv_obj_t *heading_lbl;
    lv_obj_t *empty_lbl;
    lv_obj_t *events_box;
    lv_obj_t *next_lbl;
    lv_obj_t *upcoming_box;
};

static void cal_delete_cb(lv_event_t *e) {
    free(lv_event_get_user_data(e));
}

static void cal_prev_month_cb(lv_event_t *e) {
    cal_ctx_t *ctx = (cal_ctx_t *)lv_event_get_user_data(e);
    if (ctx) {
        ui_push_card_action(ctx->page, ctx->section, ctx->card, "month", "-1");
    }
}

static void cal_next_month_cb(lv_event_t *e) {
    cal_ctx_t *ctx = (cal_ctx_t *)lv_event_get_user_data(e);
    if (ctx) {
        ui_push_card_action(ctx->page, ctx->section, ctx->card, "month", "1");
    }
}

static void cal_day_click_cb(lv_event_t *e) {
    cal_cell_t *cell = (cal_cell_t *)lv_event_get_user_data(e);
    if (!cell || !cell->cal) {
        return;
    }
    char buf[16];
    snprintf(buf, sizeof(buf), "%d", cell->index);
    ui_push_card_action(cell->cal->page, cell->cal->section, cell->cal->card, "day", buf);
}

static lv_obj_t *make_arrow_btn(lv_obj_t *parent, const char *glyph,
                                lv_event_cb_t cb, cal_ctx_t *ctx) {
    float sc = ui_scale();
    int32_t sz = ui_S(sc, 36.0f);

    lv_obj_t *btn = lv_obj_create(parent);
    lv_obj_remove_style_all(btn);
    lv_obj_set_size(btn, sz, sz);
    lv_obj_set_style_radius(btn, sz / 2, 0);
    lv_obj_set_style_bg_color(btn, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_bg_opa(btn, UI_OPA_WELL, 0);
    ui_set_press_feedback(btn);
    lv_obj_set_clickable(btn, true);
    ui_set_scrollable(btn, false);
    lv_obj_add_event_cb(btn, cb, LV_EVENT_CLICKED, ctx);

    lv_obj_t *ico = ui_make_label(btn, glyph, ui_font_icon(22.0f), UI_COL_TEXT);
    lv_obj_center(ico);
    return btn;
}

static void add_event_rows(lv_obj_t *box, int32_t inner_w,
                           const ui_event_row_t *rows, int32_t count) {
    lv_obj_clean(box);
    if (!rows || count <= 0) {
        return;
    }
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t bar_w = ui_S(sc, 4.0f);
    if (bar_w < 2) {
        bar_w = 2;
    }
    int32_t bar_h = ui_S(sc, 36.0f);
    int32_t pad_v = ui_S(sc, 5.0f);
    int32_t gap = ui_S(sc, 10.0f);

    for (int32_t i = 0; i < count; i++) {
        lv_obj_t *row = lv_obj_create(box);
        lv_obj_remove_style_all(row);
        lv_obj_set_size(row, inner_w, LV_SIZE_CONTENT);
        lv_obj_set_style_pad_ver(row, pad_v, 0);
        lv_obj_set_style_pad_column(row, gap, 0);
        lv_obj_set_layout(row, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(row, LV_FLEX_FLOW_ROW);
        lv_obj_set_flex_align(row, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
        ui_set_scrollable(row, false);

        lv_obj_t *bar = lv_obj_create(row);
        lv_obj_remove_style_all(bar);
        lv_obj_set_size(bar, bar_w, bar_h);
        lv_obj_set_style_radius(bar, bar_w / 2, 0);
        lv_obj_set_style_bg_color(bar, ui_color(rows[i].color), 0);
        lv_obj_set_style_bg_opa(bar, LV_OPA_COVER, 0);
        ui_set_scrollable(bar, false);

        lv_obj_t *col = lv_obj_create(row);
        lv_obj_remove_style_all(col);
        lv_obj_set_size(col, inner_w - bar_w - gap, LV_SIZE_CONTENT);
        lv_obj_set_flex_grow(col, 1);
        lv_obj_set_layout(col, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(col, LV_FLEX_FLOW_COLUMN);
        lv_obj_set_style_pad_row(col, ui_S(sc, 1.0f), 0);
        ui_set_scrollable(col, false);

        lv_obj_t *sum = ui_make_label(col, rows[i].summary, f->body, UI_COL_TEXT);
        lv_obj_set_width(sum, lv_pct(100));
        lv_label_set_long_mode(sum, LV_LABEL_LONG_MODE_DOTS);

        lv_obj_t *det = ui_make_label(col, rows[i].detail, f->caption, UI_COL_MUTED);
        lv_obj_set_width(det, lv_pct(100));
        lv_label_set_long_mode(det, LV_LABEL_LONG_MODE_DOTS);
    }
}

lv_obj_t *ui_card_calendar_create(lv_obj_t *parent, int page, int section, int card,
                                  int32_t width, const ui_calendar_t *c) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t pad = ui_S(sc, 14.0f);
    int32_t inner_w = width - 2 * pad;
    if (inner_w < ui_S(sc, 70.0f)) {
        inner_w = ui_S(sc, 70.0f);
    }

    lv_obj_t *obj = ui_make_card(parent, width, LV_SIZE_CONTENT);
    lv_obj_set_style_pad_left(obj, pad, 0);
    lv_obj_set_style_pad_right(obj, pad, 0);
    lv_obj_set_style_pad_bottom(obj, pad, 0);
    lv_obj_set_style_pad_top(obj, ui_S(sc, 12.0f), 0);
    lv_obj_set_style_pad_row(obj, 0, 0);
    lv_obj_set_layout(obj, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(obj, LV_FLEX_FLOW_COLUMN);

    cal_ctx_t *ctx = (cal_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return obj;
    }
    ctx->page = page;
    ctx->section = section;
    ctx->card = card;
    ctx->inner_w = inner_w;
    lv_obj_set_user_data(obj, ctx);
    lv_obj_add_event_cb(obj, cal_delete_cb, LV_EVENT_DELETE, ctx);

    /* CardHeader */
    lv_obj_t *hdr = lv_obj_create(obj);
    lv_obj_remove_style_all(hdr);
    lv_obj_set_size(hdr, inner_w, ui_S(sc, 36.0f));
    lv_obj_set_layout(hdr, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(hdr, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(hdr, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    lv_obj_set_style_pad_column(hdr, ui_S(sc, 4.0f), 0);
    ui_set_scrollable(hdr, false);

    lv_obj_t *cal_ico = ui_make_label(hdr, MDI_CALENDAR, f->ico_20, UI_COL_MUTED);
    lv_obj_set_width(cal_ico, ui_S(sc, 28.0f));

    ctx->month_lbl = ui_make_label(hdr, "", f->value_sb, UI_COL_TEXT);
    lv_obj_set_flex_grow(ctx->month_lbl, 1);
    lv_label_set_long_mode(ctx->month_lbl, LV_LABEL_LONG_MODE_DOTS);

    make_arrow_btn(hdr, MDI_CHEV_LEFT, cal_prev_month_cb, ctx);
    make_arrow_btn(hdr, MDI_CHEV_RIGHT, cal_next_month_cb, ctx);

    /* Weekday row */
    static const char *const k_weekdays[7] = {"S", "M", "T", "W", "T", "F", "S"};
    lv_obj_t *wk_row = lv_obj_create(obj);
    lv_obj_remove_style_all(wk_row);
    lv_obj_set_size(wk_row, inner_w, LV_SIZE_CONTENT);
    lv_obj_set_style_pad_top(wk_row, ui_S(sc, 10.0f), 0);
    lv_obj_set_style_pad_bottom(wk_row, ui_S(sc, 2.0f), 0);
    lv_obj_set_layout(wk_row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(wk_row, LV_FLEX_FLOW_ROW);
    ui_set_scrollable(wk_row, false);

    lv_font_t *wk_font = ui_font_inter(12.5f, 500);
    for (int i = 0; i < 7; i++) {
        lv_obj_t *wl = ui_make_label(wk_row, k_weekdays[i], wk_font, UI_COL_MUTED);
        lv_obj_set_flex_grow(wl, 1);
        lv_obj_set_style_text_align(wl, LV_TEXT_ALIGN_CENTER, 0);
    }

    /* 7-column day grid (up to 42 cells) */
    int32_t cell_h = ui_S(sc, 44.0f);
    int32_t circ_sz = ui_S(sc, 30.0f);
    ctx->grid = lv_obj_create(obj);
    lv_obj_remove_style_all(ctx->grid);
    lv_obj_set_size(ctx->grid, inner_w, 5 * cell_h);
    ui_set_scrollable(ctx->grid, false);

    for (int i = 0; i < CAL_MAX_CELLS; i++) {
        int col = i % 7;
        int row = i / 7;
        int32_t cx = (col * inner_w) / 7;
        int32_t cw = ((col + 1) * inner_w) / 7 - cx;

        cal_cell_t *cell = &ctx->cells[i];
        cell->cal = ctx;
        cell->index = i;

        cell->cell = lv_obj_create(ctx->grid);
        lv_obj_remove_style_all(cell->cell);
        lv_obj_set_pos(cell->cell, cx, row * cell_h);
        lv_obj_set_size(cell->cell, cw, cell_h);
        lv_obj_set_style_radius(cell->cell, ui_S(sc, 10.0f), 0);
        ui_set_press_feedback(cell->cell);
        lv_obj_set_clickable(cell->cell, true);
        ui_set_scrollable(cell->cell, false);
        lv_obj_add_event_cb(cell->cell, cal_day_click_cb, LV_EVENT_CLICKED, cell);

        cell->circle = lv_obj_create(cell->cell);
        lv_obj_remove_style_all(cell->circle);
        lv_obj_set_size(cell->circle, circ_sz, circ_sz);
        lv_obj_align(cell->circle, LV_ALIGN_TOP_MID, 0, ui_S(sc, 1.0f));
        lv_obj_set_style_radius(cell->circle, circ_sz / 2, 0);
        lv_obj_set_style_border_color(cell->circle, ui_color(UI_COL_TEXT), 0);
        lv_obj_set_style_border_opa(cell->circle, LV_OPA_COVER, 0);
        lv_obj_set_clickable(cell->circle, false);
        ui_set_scrollable(cell->circle, false);

        cell->num_lbl = ui_make_label(cell->circle, "", f->body, UI_COL_TEXT);
        lv_obj_center(cell->num_lbl);

        cell->dots_row = lv_obj_create(cell->cell);
        lv_obj_remove_style_all(cell->dots_row);
        lv_obj_set_size(cell->dots_row, cw, ui_S(sc, 9.0f));
        lv_obj_align(cell->dots_row, LV_ALIGN_TOP_MID, 0, ui_S(sc, 33.0f));
        lv_obj_set_layout(cell->dots_row, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(cell->dots_row, LV_FLEX_FLOW_ROW);
        lv_obj_set_flex_align(cell->dots_row, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
        lv_obj_set_style_pad_column(cell->dots_row, ui_S(sc, 3.0f), 0);
        lv_obj_set_clickable(cell->dots_row, false);
        ui_set_scrollable(cell->dots_row, false);
    }

    /* Hairline divider */
    lv_obj_t *div = lv_obj_create(obj);
    lv_obj_remove_style_all(div);
    int32_t div_h = ui_S(sc, 1.0f);
    lv_obj_set_size(div, inner_w, div_h > 0 ? div_h : 1);
    lv_obj_set_style_bg_color(div, ui_color(UI_COL_BRIGHT), 0);
    lv_obj_set_style_bg_opa(div, UI_OPA_LINE, 0);
    ui_set_scrollable(div, false);

    /* Event lists */
    lv_obj_t *lists = lv_obj_create(obj);
    lv_obj_remove_style_all(lists);
    lv_obj_set_size(lists, inner_w, LV_SIZE_CONTENT);
    lv_obj_set_style_pad_top(lists, ui_S(sc, 10.0f), 0);
    lv_obj_set_layout(lists, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(lists, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_style_pad_row(lists, 0, 0);
    ui_set_scrollable(lists, false);

    ctx->heading_lbl = ui_make_label(lists, "", f->caption_sb, UI_COL_MUTED);
    lv_obj_set_size(ctx->heading_lbl, inner_w, ui_S(sc, 22.0f));
    lv_obj_set_style_text_letter_space(ctx->heading_lbl, ui_S(sc, 0.3f), 0);

    ctx->empty_lbl = ui_make_label(lists, "No events", f->label, UI_COL_MUTED);
    lv_obj_set_size(ctx->empty_lbl, inner_w, ui_S(sc, 26.0f));

    ctx->events_box = lv_obj_create(lists);
    lv_obj_remove_style_all(ctx->events_box);
    lv_obj_set_size(ctx->events_box, inner_w, LV_SIZE_CONTENT);
    lv_obj_set_layout(ctx->events_box, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(ctx->events_box, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_style_pad_row(ctx->events_box, 0, 0);
    ui_set_scrollable(ctx->events_box, false);

    ctx->next_lbl = ui_make_label(lists, "NEXT", f->caption_sb, UI_COL_MUTED);
    lv_obj_set_size(ctx->next_lbl, inner_w, ui_S(sc, 30.0f));
    lv_obj_set_style_pad_top(ctx->next_lbl, ui_S(sc, 10.0f), 0);
    lv_obj_set_style_text_letter_space(ctx->next_lbl, ui_S(sc, 0.3f), 0);

    ctx->upcoming_box = lv_obj_create(lists);
    lv_obj_remove_style_all(ctx->upcoming_box);
    lv_obj_set_size(ctx->upcoming_box, inner_w, LV_SIZE_CONTENT);
    lv_obj_set_layout(ctx->upcoming_box, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(ctx->upcoming_box, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_style_pad_row(ctx->upcoming_box, 0, 0);
    ui_set_scrollable(ctx->upcoming_box, false);

    if (c) {
        ui_card_calendar_update(obj, c);
    }
    return obj;
}

void ui_card_calendar_update(lv_obj_t *obj, const ui_calendar_t *c) {
    if (!obj || !c) {
        return;
    }
    cal_ctx_t *ctx = (cal_ctx_t *)lv_obj_get_user_data(obj);
    if (!ctx) {
        return;
    }

    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    lv_font_t *today_font = ui_font_inter(16.0f, 700);
    int32_t cell_h = ui_S(sc, 44.0f);
    int32_t dot_sz = ui_S(sc, 9.0f);
    int32_t sel_bw = ui_S(sc, 2.0f);
    if (sel_bw < 1) {
        sel_bw = 1;
    }

    ui_set_label_text(ctx->month_lbl, c->month);

    int32_t count = c->day_count;
    if (count < 0) count = 0;
    if (count > CAL_MAX_CELLS) count = CAL_MAX_CELLS;
    int32_t rows = (count + 6) / 7;
    lv_obj_set_height(ctx->grid, rows * cell_h);

    for (int32_t i = 0; i < CAL_MAX_CELLS; i++) {
        cal_cell_t *cell = &ctx->cells[i];
        if (i >= count || !c->days) {
            lv_obj_set_hidden(cell->cell, true);
            continue;
        }
        lv_obj_set_hidden(cell->cell, false);
        const ui_day_cell_t *d = &c->days[i];

        if (d->today) {
            lv_obj_set_style_bg_color(cell->circle, ui_color(UI_COL_PRIMARY), 0);
            lv_obj_set_style_bg_opa(cell->circle, LV_OPA_COVER, 0);
            lv_obj_set_style_border_width(cell->circle, 0, 0);
        } else if (d->selected) {
            lv_obj_set_style_bg_opa(cell->circle, LV_OPA_TRANSP, 0);
            lv_obj_set_style_border_width(cell->circle, sel_bw, 0);
        } else {
            lv_obj_set_style_bg_opa(cell->circle, LV_OPA_TRANSP, 0);
            lv_obj_set_style_border_width(cell->circle, 0, 0);
        }

        ui_set_label_text(cell->num_lbl, d->number);
        lv_obj_set_style_text_font(cell->num_lbl, d->today ? today_font : f->body, 0);
        ui_rgb_t num_col = d->today ? UI_COL_BRIGHT : (d->in_month ? UI_COL_TEXT : UI_COL_FAINT);
        lv_obj_set_style_text_color(cell->num_lbl, ui_color(num_col), 0);

        lv_obj_clean(cell->dots_row);
        if (d->dots && d->dot_count > 0) {
            int32_t dc = d->dot_count > 6 ? 6 : d->dot_count;
            for (int32_t k = 0; k < dc; k++) {
                lv_obj_t *dot = lv_obj_create(cell->dots_row);
                lv_obj_remove_style_all(dot);
                lv_obj_set_size(dot, dot_sz, dot_sz);
                lv_obj_set_style_radius(dot, dot_sz / 2, 0);
                lv_obj_set_style_bg_color(dot, ui_color(d->dots[k]), 0);
                lv_obj_set_style_bg_opa(dot, LV_OPA_COVER, 0);
                lv_obj_set_clickable(dot, false);
                ui_set_scrollable(dot, false);
            }
        }
    }

    ui_set_label_text(ctx->heading_lbl, c->heading);
    lv_obj_set_hidden(ctx->empty_lbl, c->event_count > 0);
    add_event_rows(ctx->events_box, ctx->inner_w, c->events, c->event_count);

    lv_obj_set_hidden(ctx->next_lbl, c->upcoming_count <= 0);
    lv_obj_set_hidden(ctx->upcoming_box, c->upcoming_count <= 0);
    add_event_rows(ctx->upcoming_box, ctx->inner_w, c->upcoming, c->upcoming_count);
}
