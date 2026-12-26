# SPDX-License-Identifier: GPL-3.0-or-later
"""Check motion attribution against the JNI implementation with delayed fences."""
from pathlib import Path
import subprocess
import tempfile
import unittest


class MotionIntervals(unittest.TestCase):
    def test_windows(self):
        src = (Path(__file__).resolve().parents[2] / 'app/jni/display.c').read_text()
        code = src[src.index('struct MotionWindow {'):src.index('JNIEXPORT jstring JNICALL Java_dev_foldora_o3_DisplayLink_frameSummary')]
        with tempfile.TemporaryDirectory() as tmp:
            binary = Path(tmp) / 'windows'
            program = '''
#include <stdint.h>
#include <pthread.h>
#include <assert.h>
''' + code + '''
int main(void) {
  const int64_t ms = 1000000;
  note_motion(ms, 1);
  interval(&applied, 1, 2*ms);
  note_motion(30*ms, 1);
  interval(&applied, 1, 40*ms);
  assert(applied.gesture[0].over33 == 1);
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
}
'''
            subprocess.run(['cc', '-std=c11', '-pthread', '-x', 'c', '-', '-o', binary],
                           input=program, text=True, check=True)
            subprocess.run([binary], check=True)
