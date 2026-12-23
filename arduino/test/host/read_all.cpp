// From arduino/: mkdir -p .pio && c++ -std=c++11 -Itest/host -Isrc test/host/read_all.cpp src/K7Lamp.cpp -o .pio/read_all && .pio/read_all
#include "K7Lamp.h"
#include <cassert>

uint32_t ticks;
Bytes stream;
size_t offset, boundary;

static bool receive(const Bytes& data, size_t split, LampState& out) {
    stream = data;
    boundary = split;
    offset = 0;
    ticks = 0;
    K7Lamp lamp;
    return lamp.readAll(out);
}

static Bytes frame(uint8_t rows, const String& name, bool mode) {
    Bytes data{0xab,0xaa,0xbb,0x42,1,2,3,4,5,6,rows};
    for (uint8_t i = 0; i < rows; ++i)
        data.insert(data.end(), {i,10,11,12,13,14,15,uint8_t(50+i)});
    data.push_back(mode);
    data.insert(data.end(), name.begin(), name.end());
    data.push_back(0xbb);
    return data;
}

static void check(const Bytes& data, const char* name, bool mode) {
    for (Bytes wire : {Bytes{0xab,0xaa,0xa5,0xa1}, Bytes{}}) {
        wire.insert(wire.end(), data.begin(), data.end());
        for (size_t split = wire.size(); split > 0; --split) {
            LampState out;
            assert(receive(wire, split, out));
            assert(out.valid && out.autoMode == mode && !strcmp(out.name, name));
            assert(!memcmp(out.manual, data.data()+4, 6));
            assert(!memcmp(out.schedule, data.data()+11, data[10]*8));
            assert(ticks < 5000);
        }
    }
}

int main() {
    Bytes full = frame(24, String("K7_Pro00000") + String(6, '\0'), false);
    assert(full.size() == 222 && full[202] == 73 && full[203] == 0);
    check(full, "K7_Pro00000", false);
    check(frame(24, "K7_Pro00000", true), "K7_Pro00000", true);
    Bytes shortFrame = frame(2, "Mini", true);
    shortFrame[2] = 0xa5;
    shortFrame[3] = 0xa1;
    check(shortFrame, "Mini", true);
    LampState out;
    for (size_t n = 0; n < full.size(); ++n)
        assert(!receive(Bytes(full.begin(), full.begin()+n), n, out));
    assert(!receive(frame(25, "Mini", true), 0, out));
    assert(!receive(frame(2, String(12, 'x'), true), 0, out));
    full[220] = 'x';
    assert(!receive(full, 0, out));
    full[220] = 0;
    full[0] = 0;
    assert(!receive(full, 0, out));
    full[0] = 0xab;
    full.pop_back();
    full.resize(300, 0);
    assert(!receive(full, 0, out));
    assert(offset == 222);
    assert(!receive(Bytes{0xab, 0xaa, 0xa5, 0xa1}, 0, out));
    assert(ticks == 5000);
}
