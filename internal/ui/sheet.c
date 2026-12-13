#include "ui_internal.h"

lv_obj_t *ui_sheet_create(lv_obj_t *parent) {
    lv_obj_t *obj = lv_obj_create(parent);
    lv_obj_remove_style_all(obj);
    lv_obj_set_size(obj, lv_pct(100), lv_pct(100));
    lv_obj_set_style_bg_color(obj, ui_color(UI_COL_SCRIM), 0);
    lv_obj_set_style_bg_opa(obj, 150, 0);
    ui_set_scrollable(obj, false);
    return obj;
}

void ui_sheet_update(lv_obj_t *obj, bool open, const ui_sheet_t *s) {
    (void)obj; (void)open; (void)s;
}

void ui_sheet_tick_motion(lv_obj_t *obj, float motion_t) {
    (void)obj; (void)motion_t;
}
