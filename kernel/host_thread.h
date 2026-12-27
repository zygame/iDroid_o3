// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once
#include <pthread.h>

namespace idroid {

// pthread_create for every thread of the kernel's: it starts with kDumpSignal blocked (a
// thread that will run guest code takes it in thread_prepare).
int create_host_thread(pthread_t* t, const pthread_attr_t* attr, void* (*main)(void*), void* arg);

// This thread is being ended by thread_terminate: a wait should end without taking anything.
bool thread_ending();

}  // namespace idroid
