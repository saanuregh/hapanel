#include "ui_internal.h"

#include <stdio.h>

lv_obj_t *ui_card_clock_create(lv_obj_t *parent, int page, int section, int card,
                               int32_t width, const ui_clock_t *c) {
    (void)page; (void)section; (void)card;
    lv_obj_t *obj = ui_make_card(parent, width, ui_S(ui_scale(), 96.0f));
    lv_obj_t *lbl = ui_make_label(obj, c ? c->title : "", ui_fonts()->large_sb, UI_COL_TEXT);
    lv_obj_center(lbl);
    lv_obj_set_user_data(obj, lbl);
    ui_clock_register(obj);
    int h = 0, m = 0, s = 0;
    ui_clock_current(&h, &m, &s);
    ui_card_clock_tick(obj, h, m, s);
    return obj;
}

void ui_card_clock_update(lv_obj_t *obj, const ui_clock_t *c) {
    (void)obj; (void)c;
}

void ui_card_clock_tick(lv_obj_t *obj, int hour, int minute, int second) {
    (void)second;
    if (!obj) return;
    char buf[16];
    snprintf(buf, sizeof(buf), "%02d:%02d", hour, minute);
    ui_set_label_text((lv_obj_t *)lv_obj_get_user_data(obj), buf);
}
