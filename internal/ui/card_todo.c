#include "ui_internal.h"

#include <stdlib.h>
#include <string.h>

#define MDI_TODO_HDR   "\xF3\xB0\xA2\xA8" /* U+F08A8 */
#define MDI_CHECK_CIRC "\xF3\xB0\x97\xA1" /* U+F05E1 */
#define MDI_CHECK      "\xF3\xB0\x84\xAC" /* U+F012C */

typedef struct {
    int page;
    int section;
    int card;
    int32_t inner_w;

    lv_obj_t *title_lbl;
    lv_obj_t *open_lbl;
    lv_obj_t *empty_row;
    lv_obj_t *items_box;
} todo_ctx_t;

typedef struct {
    int page;
    int section;
    int card;
    bool ticked;
    char *uid;
} todo_item_ctx_t;

static void todo_delete_cb(lv_event_t *e) {
    free(lv_event_get_user_data(e));
}

static void todo_item_delete_cb(lv_event_t *e) {
    todo_item_ctx_t *ictx = (todo_item_ctx_t *)lv_event_get_user_data(e);
    if (ictx) {
        free(ictx->uid);
        free(ictx);
    }
}

static void todo_item_click_cb(lv_event_t *e) {
    todo_item_ctx_t *ictx = (todo_item_ctx_t *)lv_event_get_user_data(e);
    if (!ictx || ictx->ticked || !ictx->uid) {
        return;
    }
    ui_push_card_action(ictx->page, ictx->section, ictx->card, "done", ictx->uid);
}

lv_obj_t *ui_card_todo_create(lv_obj_t *parent, int page, int section, int card,
                              int32_t width, const ui_todo_t *t) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t pad = ui_S(sc, 14.0f);
    int32_t inner_w = width - 2 * pad;
    if (inner_w < ui_S(sc, 60.0f)) {
        inner_w = ui_S(sc, 60.0f);
    }

    lv_obj_t *obj = ui_make_card(parent, width, LV_SIZE_CONTENT);
    lv_obj_set_style_pad_left(obj, pad, 0);
    lv_obj_set_style_pad_right(obj, pad, 0);
    lv_obj_set_style_pad_top(obj, ui_S(sc, 12.0f), 0);
    lv_obj_set_style_pad_bottom(obj, ui_S(sc, 8.0f), 0);
    lv_obj_set_style_pad_row(obj, 0, 0);
    lv_obj_set_layout(obj, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(obj, LV_FLEX_FLOW_COLUMN);

    todo_ctx_t *ctx = (todo_ctx_t *)calloc(1, sizeof(*ctx));
    if (!ctx) {
        return obj;
    }
    ctx->page = page;
    ctx->section = section;
    ctx->card = card;
    ctx->inner_w = inner_w;
    lv_obj_set_user_data(obj, ctx);
    lv_obj_add_event_cb(obj, todo_delete_cb, LV_EVENT_DELETE, ctx);

    /* CardHeader */
    lv_obj_t *hdr = lv_obj_create(obj);
    lv_obj_remove_style_all(hdr);
    lv_obj_set_size(hdr, inner_w, ui_S(sc, 36.0f));
    lv_obj_set_layout(hdr, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(hdr, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(hdr, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    lv_obj_set_style_pad_column(hdr, ui_S(sc, 4.0f), 0);
    ui_set_scrollable(hdr, false);

    lv_obj_t *hdr_ico = ui_make_label(hdr, MDI_TODO_HDR, f->ico_20, UI_COL_MUTED);
    lv_obj_set_width(hdr_ico, ui_S(sc, 28.0f));

    ctx->title_lbl = ui_make_label(hdr, "", f->value_sb, UI_COL_TEXT);
    lv_obj_set_flex_grow(ctx->title_lbl, 1);
    lv_label_set_long_mode(ctx->title_lbl, LV_LABEL_LONG_MODE_DOTS);

    ctx->open_lbl = ui_make_label(hdr, "", ui_font_inter(13.5f, 500), UI_COL_MUTED);

    /* Empty state */
    ctx->empty_row = lv_obj_create(obj);
    lv_obj_remove_style_all(ctx->empty_row);
    lv_obj_set_size(ctx->empty_row, inner_w, ui_S(sc, 40.0f));
    lv_obj_set_layout(ctx->empty_row, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(ctx->empty_row, LV_FLEX_FLOW_ROW);
    lv_obj_set_flex_align(ctx->empty_row, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
    lv_obj_set_style_pad_column(ctx->empty_row, ui_S(sc, 10.0f), 0);
    ui_set_scrollable(ctx->empty_row, false);

    ui_make_label(ctx->empty_row, MDI_CHECK_CIRC, ui_font_icon(22.0f), UI_COL_GOOD);
    ui_make_label(ctx->empty_row, "Nothing to do", f->body, UI_COL_MUTED);

    /* Items container */
    ctx->items_box = lv_obj_create(obj);
    lv_obj_remove_style_all(ctx->items_box);
    lv_obj_set_size(ctx->items_box, inner_w, LV_SIZE_CONTENT);
    lv_obj_set_layout(ctx->items_box, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(ctx->items_box, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_style_pad_row(ctx->items_box, 0, 0);
    ui_set_scrollable(ctx->items_box, false);

    if (t) {
        ui_card_todo_update(obj, t);
    }
    return obj;
}

void ui_card_todo_update(lv_obj_t *obj, const ui_todo_t *t) {
    if (!obj || !t) {
        return;
    }
    todo_ctx_t *ctx = (todo_ctx_t *)lv_obj_get_user_data(obj);
    if (!ctx) {
        return;
    }

    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t row_h = ui_S(sc, 50.0f);
    int32_t chk_sz = ui_S(sc, 24.0f);
    int32_t chk_bw = ui_S(sc, 2.0f);
    if (chk_bw < 1) {
        chk_bw = 1;
    }
    int32_t div_h = ui_S(sc, 1.0f);
    if (div_h < 1) {
        div_h = 1;
    }

    ui_set_label_text(ctx->title_lbl, t->title);
    ui_set_label_text(ctx->open_lbl, t->open_count);

    bool empty = (!t->items || t->item_count <= 0);
    lv_obj_set_hidden(ctx->empty_row, !empty);
    lv_obj_set_hidden(ctx->items_box, empty);
    lv_obj_clean(ctx->items_box);

    if (empty) {
        return;
    }

    for (int32_t i = 0; i < t->item_count; i++) {
        const ui_todo_row_t *item = &t->items[i];

        lv_obj_t *row = lv_obj_create(ctx->items_box);
        lv_obj_remove_style_all(row);
        lv_obj_set_size(row, ctx->inner_w, row_h);
        lv_obj_set_style_bg_color(row, ui_color(UI_COL_BRIGHT), 0);
        lv_obj_set_style_bg_opa(row, LV_OPA_TRANSP, 0);
        ui_set_scrollable(row, false);

        todo_item_ctx_t *ictx = (todo_item_ctx_t *)calloc(1, sizeof(*ictx));
        if (ictx) {
            ictx->page = ctx->page;
            ictx->section = ctx->section;
            ictx->card = ctx->card;
            ictx->ticked = item->ticked;
            ictx->uid = strdup(ui_str(item->uid));
            lv_obj_add_event_cb(row, todo_item_delete_cb, LV_EVENT_DELETE, ictx);
            if (!item->ticked) {
                lv_obj_set_clickable(row, true);
                lv_obj_set_style_bg_opa(row, UI_OPA_WASH, LV_STATE_PRESSED);
                lv_obj_add_event_cb(row, todo_item_click_cb, LV_EVENT_CLICKED, ictx);
            }
        }

        if (i > 0) {
            lv_obj_t *div = lv_obj_create(row);
            lv_obj_remove_style_all(div);
            lv_obj_set_pos(div, 0, 0);
            lv_obj_set_size(div, ctx->inner_w, div_h);
            lv_obj_set_style_bg_color(div, ui_color(UI_COL_BRIGHT), 0);
            lv_obj_set_style_bg_opa(div, UI_OPA_WELL, 0);
            lv_obj_set_clickable(div, false);
            ui_set_scrollable(div, false);
        }

        lv_obj_t *inner = lv_obj_create(row);
        lv_obj_remove_style_all(inner);
        lv_obj_set_pos(inner, 0, 0);
        lv_obj_set_size(inner, ctx->inner_w, row_h);
        lv_obj_set_layout(inner, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(inner, LV_FLEX_FLOW_ROW);
        lv_obj_set_flex_align(inner, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
        lv_obj_set_style_pad_column(inner, ui_S(sc, 12.0f), 0);
        lv_obj_set_clickable(inner, false);
        ui_set_scrollable(inner, false);

        lv_obj_t *chk = lv_obj_create(inner);
        lv_obj_remove_style_all(chk);
        lv_obj_set_size(chk, chk_sz, chk_sz);
        lv_obj_set_style_radius(chk, chk_sz / 2, 0);
        lv_obj_set_clickable(chk, false);
        ui_set_scrollable(chk, false);

        if (item->ticked) {
            lv_obj_set_style_bg_color(chk, ui_color(UI_COL_GOOD), 0);
            lv_obj_set_style_bg_opa(chk, LV_OPA_COVER, 0);
            lv_obj_t *tick = ui_make_label(chk, MDI_CHECK, f->ico_16, UI_COL_BACKGROUND);
            lv_obj_center(tick);
        } else {
            lv_obj_set_style_border_width(chk, chk_bw, 0);
            lv_obj_set_style_border_color(chk, ui_color(UI_COL_MUTED), 0);
            lv_obj_set_style_border_opa(chk, LV_OPA_COVER, 0);
        }

        lv_obj_t *col = lv_obj_create(inner);
        lv_obj_remove_style_all(col);
        lv_obj_set_size(col, ctx->inner_w - chk_sz - ui_S(sc, 12.0f), LV_SIZE_CONTENT);
        lv_obj_set_flex_grow(col, 1);
        lv_obj_set_layout(col, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(col, LV_FLEX_FLOW_COLUMN);
        lv_obj_set_style_pad_row(col, ui_S(sc, 1.0f), 0);
        lv_obj_set_clickable(col, false);
        ui_set_scrollable(col, false);

        lv_obj_t *sum = ui_make_label(col, item->summary, f->body,
                                      item->ticked ? UI_COL_MUTED : UI_COL_TEXT);
        lv_obj_set_width(sum, lv_pct(100));
        lv_label_set_long_mode(sum, LV_LABEL_LONG_MODE_DOTS);

        if (item->due && item->due[0] != '\0') {
            ui_rgb_t due_col = (item->late && !item->ticked) ? UI_COL_BAD : UI_COL_MUTED;
            lv_obj_t *due = ui_make_label(col, item->due, f->caption, due_col);
            lv_obj_set_width(due, lv_pct(100));
            lv_label_set_long_mode(due, LV_LABEL_LONG_MODE_DOTS);
        }
    }
}
