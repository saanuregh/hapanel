#include "ui_internal.h"

lv_obj_t *ui_card_todo_create(lv_obj_t *parent, int page, int section, int card,
                              int32_t width, const ui_todo_t *t) {
    (void)page; (void)section; (void)card;
    lv_obj_t *obj = ui_make_card(parent, width, ui_S(ui_scale(), 120.0f));
    lv_obj_t *lbl = ui_make_label(obj, t ? t->title : "", ui_fonts()->body_sb, UI_COL_TEXT);
    lv_obj_set_pos(lbl, ui_S(ui_scale(), 14.0f), ui_S(ui_scale(), 12.0f));
    lv_obj_set_user_data(obj, lbl);
    return obj;
}

void ui_card_todo_update(lv_obj_t *obj, const ui_todo_t *t) {
    if (!obj || !t) return;
    ui_set_label_text((lv_obj_t *)lv_obj_get_user_data(obj), t->title);
}
