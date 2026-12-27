# SPDX-License-Identifier: GPL-3.0-or-later
"""Check motion attribution against the JNI implementation with delayed fences."""
from pathlib import Path
import subprocess
import tempfile
import unittest


class MotionIntervals(unittest.TestCase):
    def test_windows(self):
        src_root = Path(__file__).resolve().parents[2]
        src = (src_root / 'app/jni/display.c').read_text()
        code = src[src.index('struct MotionWindow {'):src.index('JNIEXPORT jstring JNICALL Java_dev_foldora_o3_DisplayLink_frameSummary')]
        with tempfile.TemporaryDirectory() as tmp:
            binary = Path(tmp) / 'windows'
            program = '''
#include "kernel/duo_cadence.h"
#include <stdatomic.h>
static _Atomic float g_display_rate;
#include <stdint.h>
#include <pthread.h>
#include <assert.h>
''' + code + '''
int main(void) {
  struct CdPage page = {0};
  cd_page = &page;
  atomic_store(&g_display_rate, 90);
  const int64_t ms = 1000000;
  note_motion(ms, 1);
  interval(&applied, 1, 2*ms);
  note_motion(30*ms, 1);
  interval(&applied, 1, 40*ms);
  assert(applied.gesture[0].over33 == 1);
  atomic_store(&g_display_rate, 120);
  note_motion(50*ms, 2);
  interval(&presented, 1, 10*ms);
  interval(&presented, 1, 34*ms);
  assert(presented.gesture[0].over22 == 1 && !presented.gesture[0].over33);
  interval(&presented, 1, 55*ms);
  interval(&presented, 1, 85*ms);
  interval(&presented, 1, 291*ms);
  assert(presented.gesture[1].count == 1 && presented.gesture[1].sum == 30*ms);
  note_motion(300*ms, 2);
  interval(&presented, 1, 305*ms);
  note_motion(310*ms, 0);
  interval(&presented, 1, 315*ms);
  assert(presented.gesture[1].count == 1);
  interval(&presented, 2, 320*ms);
  assert(!presented.gesture[1].count);
  assert(page.bucket[cd_rate(90)].gap[CD_SUBMIT].over33 == 1);
  assert(page.bucket[cd_rate(90)].gap[CD_GLASS].over22 == 1);
  assert(page.bucket[CD_RATES + cd_rate(120)].gap[CD_GLASS].ns == 30*ms);
  assert(page.bucket[CD_RATES + cd_rate(120)].gap[CD_GLASS].count == 1);
  for (int i = 0; i < 25; ++i) note_motion((400+50*i)*ms, 1);
  assert(cd_at(10*ms, 11*ms) == &page.bucket[cd_rate(90)]);
  assert(!cd_at(1599*ms, 1601*ms));
  assert(cd_at(1601*ms, 1602*ms) == &page.bucket[cd_rate(120)]);
  for (int i = 25; i < CD_WINDOWS; ++i) note_motion((400+50*i)*ms, 1);
  assert(!cd_at(10*ms, 11*ms));
}
'''
            subprocess.run(['cc', '-I', str(src_root), '-std=gnu11', '-pthread', '-x', 'c', '-', '-o', binary],
                           input=program, text=True, check=True)
            subprocess.run([binary], check=True)
