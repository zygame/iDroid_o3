// SPDX-License-Identifier: GPL-3.0-or-later
// No camera, SDK or images. Simulate the video edges on the V68 guest.
#include <cassert>
#include <cmath>
#include <cstdio>
#include <cstring>
#include <string_view>
#include <vector>

#include "../../guest/camera/DuoCameraPolicy.h"

struct Node {
  const char* type = "";
  std::vector<Node*> outputs;
  Node* next = nullptr;
  int enabled = 1, suspended = 0, discards = 0, video = 1, secure = 0;
  bool emit = true;
};

using Obj = Node*;
static Obj prop(Obj obj, std::string_view name) {
  if (!obj) return nullptr;
  if (name == "node") return obj->next;
  if (name == "outputs" || name == "connection" || name == "input") return obj;
  return nullptr;
}
static int flag(Obj obj, std::string_view key) {
  if (!obj) return -1;
  if (key == "mediaTypeIsVideo") return obj->video;
  if (key == "mediaTypeIsSecureVideo") return obj->secure;
  if (key == "isEnabled") return obj->enabled;
  if (key == "suspended") return obj->suspended;
  if (key == "discardsSampleData") return obj->discards;
  return -1;
}
static long number(Obj obj, std::string_view name) {
  return obj && name == "count" ? static_cast<long>(obj->outputs.size()) : -1;
}
static Obj at(Obj obj, long i) { return obj->outputs[i]; }
static bool has(Obj obj, std::string_view name) { return obj && name == "emitSampleBuffer:" && obj->emit; }
static bool namedNode(Obj obj, std::string_view name) { return obj && name == obj->type; }

#include "../../guest/camera/DuoPreviewRoute.h"

static void graph() {
  const char* names[] = {"BWPreviewStitcherNode", "BWPixelTransferNode", "BWFanOutNode",
                         "BWStreamingFilterNode", "BWAssistiveOverlayNode", "BWFanOutNode", "BWImageQueueSinkNode"};
  Node nodes[7], ports[6], side;
  for (int i = 0; i < 7; ++i) {
    nodes[i].type = names[i];
    if (i < 6) {
      ports[i].next = &nodes[i + 1];
      nodes[i].outputs.push_back(&ports[i]);
    }
  }
  Obj root = nullptr;
  auto route = [&] { return duoPreviewEnd(nodes, &root); };
  assert(route() == &ports[5] && root == &ports[0]);
  for (int i = 0; i < 6; ++i) {
    auto& p = ports[i];
    p.suspended = 1;
    assert(!route());
    p.suspended = 0;
    p.enabled = 0;
    assert(!route());
    p.enabled = 1;
    p.secure = 1;
    assert(!route());
    p.secure = -1;
    assert(!route());
    p.secure = 0;
    p.discards = 1;
    assert(!route());
    p.discards = 0;
    p.video = 0;
    assert(!route());
    p.video = 1;
    p.emit = false;
    assert(!route());
    p.emit = true;
    p.next = nodes;
    assert(!route());
    p.next = &nodes[i + 1];
    assert(route() == &ports[5]);
  }
  side.next = &nodes[3];
  nodes[2].outputs.push_back(&side);
  assert(!route());
  side.suspended = 1;
  assert(route() == &ports[5]);
  side.suspended = 0;
  side.discards = 1;
  assert(route() == &ports[5]);
  side.discards = 0;
  side.enabled = 0;
  assert(route() == &ports[5]);
  nodes[5].outputs.push_back(&side);
  side.enabled = 1;
  nodes[2].outputs.pop_back();
  side.next = &nodes[6];
  assert(!route());
  nodes[5].outputs.pop_back();
  nodes[6].type = "BWMovieFileSinkNode";
  assert(!route());
}

static void sessions() {
  Node input, end, other;
  DuoPreviewState a{}, b{};
  for (int i = 0; i < 3; ++i) assert(!duoTryPreview(&a, &input, &end, 1 + i * .033));
  assert(duoTryPreview(&a, &input, &end, 1.1));
  assert(!duoTryPreview(&b, &input, &end, 1.1));
  b.emitted = 1; // a healthy stitcher never takes the alternate path
  for (int i = 1; i < 80; ++i) {
    assert(!duoTryPreview(&b, &input, &end, 1.1 + i * .033));
    assert(duoTryPreview(&a, &input, &end, 1.1 + i * .033));
  }
  a.emitted = 1; // late output
  assert(!duoTryPreview(&a, &input, &end, 3.8));
  assert(!duoTryPreview(&a, &input, &end, 3.8) && a.emitted);
  assert(!duoTryPreview(&a, &other, &end, 3.9) && !a.emitted);
  assert(!duoTryPreview(&a, &input, &end, 4));
  assert(!duoTryPreview(&a, &input, &end, 4.1));
  assert(!duoTryPreview(&a, &input, &end, 4.2));
  assert(!duoTryPreview(&a, &input, &other, 4.3)); // new destination
  assert(!duoTryPreview(&a, &input, &other, 4.4));
  assert(!duoTryPreview(&a, &input, &other, 4.5));
  assert(!duoTryPreview(&a, &input, &other, 8)); // stop and resume
  assert(!duoTryPreview(&a, &input, &other, 7)); // timestamp discontinuity
  assert(!duoTryPreview(&a, &input, nullptr, 8.1));
  assert(!duoTryPreview(&a, &input, &end, NAN));
  assert(!a.attempts && !a.input && !a.end);
}

int main() {
  assert(duoRearAngle(475.5, 669) == 180 && duoRearAngle(951, 669) == 180);
  assert(duoRearAngle(466, 678) == 90 && duoRearAngle(669, 951) == 0);
  assert(!duoRearAngle(200, 200) && !duoRearAngle(479, 678) && !duoRearAngle(NAN, 669));
  assert(!duoFrontPorts(0, 0, 0, 0));
  assert(duoFrontPorts(1, 1, 0, 0) && duoFrontPorts(0, 0, 1, 1));
  assert(!duoFrontPorts(1, 1, 1, 0) && !duoFrontPorts(1, 0, 1, 1));
  assert(!duoFrontPorts(1, 0, 0, 0) && !duoFrontPorts(0, 0, 1, 0));
  graph();
  sessions();
  std::puts("ok Duo camera preview eligibility, angle, graph and session boundaries");
}
