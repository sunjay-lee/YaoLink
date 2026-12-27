#pragma once
#include <cstdint>
#include <cstring>

// The channel is a local byte-mode pipe. No structs with ABI-dependent padding
// are copied to the wire. Only a poll can introduce a previously unseen ID.
namespace yl {
using Byte = std::uint8_t;
struct Id {
    Byte data[16]{};
    bool operator==(const Id& other) const { return std::memcmp(data, other.data, sizeof data) == 0; }
    bool valid() const { return !(*this == Id{}); }
};
struct Request {
    Byte data[17]{};
    explicit Request(const Id* claim) {
        data[0] = claim ? 2 : 1;
        if (claim) std::memcpy(data + 1, claim->data, sizeof claim->data);
    }
};
struct Reply {
    Byte data[19]{};
    Id id() const {
        Id value;
        std::memcpy(value.data, data + 1, sizeof value.data);
        return value;
    }
    unsigned length() const { return data[17] | (unsigned(data[18]) << 8); }
    bool pollValid() const { return data[0] == 1 && id().valid() && length() == 0; }
    bool claimValid(const Id& expected) const {
        return expected.valid() && data[0] == 2 && id() == expected &&
               length() >= 2 && length() <= 512 && length() % 2 == 0;
    }
};
static_assert(sizeof(Request) == 17 && sizeof(Reply) == 19);
inline bool validPassword(const void* bytes, unsigned size) {
    if (!bytes || size < 2 || size > 512 || size % 2 != 0) return false;
    const auto* v = static_cast<const Byte*>(bytes);
    bool expectLow = false;
    for (unsigned i = 0; i < size; i += 2) {
        unsigned code = v[i] | (unsigned(v[i + 1]) << 8);
        if (!code || (expectLow != (code >= 0xdc00 && code <= 0xdfff))) return false;
        expectLow = code >= 0xd800 && code <= 0xdbff;
    }
    return !expectLow;
}
}
