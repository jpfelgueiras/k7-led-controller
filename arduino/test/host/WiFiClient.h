#pragma once
#include <vector>

using Bytes = std::vector<uint8_t>;
extern Bytes stream;
extern size_t offset, boundary;

class WiFiClient {
public:
    bool connect(const char*, uint16_t, int32_t) { return true; }
    bool connected() { return true; }
    void stop() {}
    void setTimeout(uint32_t) {}
    void write(uint8_t) {}
    void write(const uint8_t*, size_t) {}
    int available() {
        return (offset < boundary ? boundary : stream.size()) - offset;
    }
    int read(uint8_t* dst, size_t n) {
        n = min(n, size_t(available()));
        memcpy(dst, stream.data() + offset, n);
        offset += n;
        return n;
    }
};
