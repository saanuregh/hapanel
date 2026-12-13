#include "ui_internal.h"

lv_obj_t *ui_card_calendar_create(lv_obj_t *parent, int page, int section, int card,
                                  int32_t width, const ui_calendar_t *c) {
    (void)page; (void)section; (void)card;
    lv_obj_t *obj = ui_make_card(parent, width, ui_S(ui_scale(), 180.0f));
    lv_obj_t *lbl = ui_make_label(obj, c ? c->month : "", ui_fonts()->body_sb, UI_COL_TEXT);
    lv_obj_set_pos(lbl, ui_S(ui_scale(), 14.0f), ui_S(ui_scale(), 12.0f));
    lv_obj_set_user_data(obj, lbl);
    return obj;
}

void ui_card_calendar_update(lv_obj_t *obj, const ui_calendar_t *c) {
    if (!obj || !c) return;
    ui_set_label_text((lv_obj_t *)lv_obj_get_user_data(obj), c->month);
}
