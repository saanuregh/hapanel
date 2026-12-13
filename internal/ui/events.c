#include "ui_internal.h"

#include <stdio.h>
#include <string.h>

#define MOTION_REG_CAP 64
#define CLOCK_REG_CAP  32

static struct {
    ui_event_t events[UI_EVENT_QUEUE_CAP];
    int ev_head;
    int ev_tail;
    int ev_count;

    float motion_t;
    lv_obj_t *motion_objs[MOTION_REG_CAP];
    int motion_count;

    int hour;
    int minute;
    int second;
    lv_obj_t *clock_objs[CLOCK_REG_CAP];
    int clock_count;
} g_ev;

void ui_events_reset(void) {
    memset(&g_ev, 0, sizeof(g_ev));
}

void ui_push_event(const ui_event_t *ev) {
    if (!ev || g_ev.ev_count >= UI_EVENT_QUEUE_CAP) {
        return;
    }
    g_ev.events[g_ev.ev_tail] = *ev;
    g_ev.ev_tail = (g_ev.ev_tail + 1) % UI_EVENT_QUEUE_CAP;
    g_ev.ev_count++;
}

void ui_push_simple(ui_event_kind_t kind) {
    ui_event_t ev;
    memset(&ev, 0, sizeof(ev));
    ev.kind = kind;
    ui_push_event(&ev);
}

void ui_push_tap(int page, int section, int card) {
    ui_event_t ev;
    memset(&ev, 0, sizeof(ev));
    ev.kind = UI_EVENT_TAP;
    ev.page = page;
    ev.section = section;
    ev.card = card;
    ui_push_event(&ev);
}

void ui_push_hold(int page, int section, int card) {
    ui_event_t ev;
    memset(&ev, 0, sizeof(ev));
    ev.kind = UI_EVENT_HOLD;
    ev.page = page;
    ev.section = section;
    ev.card = card;
    ui_push_event(&ev);
}

void ui_push_hold_entity(const char *entity) {
    ui_event_t ev;
    memset(&ev, 0, sizeof(ev));
    ev.kind = UI_EVENT_HOLD_ENTITY;
    if (entity) {
        snprintf(ev.name, sizeof(ev.name), "%s", entity);
    }
    ui_push_event(&ev);
}

void ui_push_card_action(int page, int section, int card, const char *name, const char *value) {
    ui_event_t ev;
    memset(&ev, 0, sizeof(ev));
    ev.kind = UI_EVENT_CARD_ACTION;
    ev.page = page;
    ev.section = section;
    ev.card = card;
    if (name) {
        snprintf(ev.name, sizeof(ev.name), "%s", name);
    }
    if (value) {
        snprintf(ev.value, sizeof(ev.value), "%s", value);
    }
    ui_push_event(&ev);
}

int hapanel_ui_poll_event(ui_event_t *out) {
    if (!out || g_ev.ev_count <= 0) {
        return 0;
    }
    *out = g_ev.events[g_ev.ev_head];
    g_ev.ev_head = (g_ev.ev_head + 1) % UI_EVENT_QUEUE_CAP;
    g_ev.ev_count--;
    return 1;
}

float ui_motion_t(void) {
    return g_ev.motion_t;
}

static void motion_obj_delete_cb(lv_event_t *e) {
    ui_motion_unregister(lv_event_get_target_obj(e));
}

void ui_motion_register(lv_obj_t *obj) {
    if (!obj || g_ev.motion_count >= MOTION_REG_CAP) {
        return;
    }
    for (int i = 0; i < g_ev.motion_count; i++) {
        if (g_ev.motion_objs[i] == obj) {
            return;
        }
    }
    g_ev.motion_objs[g_ev.motion_count++] = obj;
    lv_obj_add_event_cb(obj, motion_obj_delete_cb, LV_EVENT_DELETE, NULL);
}

void ui_motion_unregister(lv_obj_t *obj) {
    for (int i = 0; i < g_ev.motion_count; i++) {
        if (g_ev.motion_objs[i] == obj) {
            g_ev.motion_objs[i] = g_ev.motion_objs[--g_ev.motion_count];
            return;
        }
    }
}

void ui_motion_advance(float dt) {
    g_ev.motion_t += dt;
    for (int i = 0; i < g_ev.motion_count; i++) {
        if (g_ev.motion_objs[i]) {
            lv_obj_invalidate(g_ev.motion_objs[i]);
        }
    }
}

void ui_clock_current(int *hour, int *minute, int *second) {
    if (hour) *hour = g_ev.hour;
    if (minute) *minute = g_ev.minute;
    if (second) *second = g_ev.second;
}

static void clock_obj_delete_cb(lv_event_t *e) {
    ui_clock_unregister(lv_event_get_target_obj(e));
}

void ui_clock_register(lv_obj_t *clock_card) {
    if (!clock_card || g_ev.clock_count >= CLOCK_REG_CAP) {
        return;
    }
    for (int i = 0; i < g_ev.clock_count; i++) {
        if (g_ev.clock_objs[i] == clock_card) {
            return;
        }
    }
    g_ev.clock_objs[g_ev.clock_count++] = clock_card;
    lv_obj_add_event_cb(clock_card, clock_obj_delete_cb, LV_EVENT_DELETE, NULL);
}

void ui_clock_unregister(lv_obj_t *clock_card) {
    for (int i = 0; i < g_ev.clock_count; i++) {
        if (g_ev.clock_objs[i] == clock_card) {
            g_ev.clock_objs[i] = g_ev.clock_objs[--g_ev.clock_count];
            return;
        }
    }
}

void ui_clock_set_all(int hour, int minute, int second) {
    g_ev.hour = hour;
    g_ev.minute = minute;
    g_ev.second = second;
    for (int i = 0; i < g_ev.clock_count; i++) {
        if (g_ev.clock_objs[i]) {
            ui_card_clock_tick(g_ev.clock_objs[i], hour, minute, second);
        }
    }
}
