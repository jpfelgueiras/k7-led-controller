#pragma once
#include <algorithm>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <string>
using std::min;
using String = std::string;
extern uint32_t ticks;
inline uint32_t millis() { return ticks; }
inline void delay(uint32_t ms) { ticks += ms; }
static struct FakeSerial {
    void printf(const char*, ...) {}
} Serial;
