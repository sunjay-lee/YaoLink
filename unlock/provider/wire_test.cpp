#include "wire.hpp"
#include <cassert>
#include <cstdio>
using namespace yl;
int main() {
    Request poll(nullptr);
    assert(poll.data[0] == 1);
    for (int i=1; i<17; ++i) assert(!poll.data[i]);
    Reply r;
    assert(!r.pollValid());
    r.data[0] = 1;
    assert(!r.pollValid());
    r.data[16] = 0xf1;
    assert(r.pollValid());
    Id current = r.id();
    Request claim(&current);
    assert(claim.data[0] == 2 && claim.data[16] == 0xf1);
    assert(!r.claimValid(current));
    r.data[0] = 2;
    for (unsigned n=0; n<65536; ++n) {
        r.data[17] = n & 255;
        r.data[18] = n >> 8;
        assert(!r.pollValid());
        assert(r.claimValid(current) == (n > 0 && n <= 512 && !(n & 1)));
        assert(!r.claimValid(Id{}));
    }
    r.data[17] = 2;
    r.data[18] = 0;
    r.data[1] ^= 1;
    assert(!r.claimValid(current));
    const Byte ok[] = {0x41,0, 0x00,0x4e, 0x3d,0xd8,0x00,0xde};
    const Byte nul[] = {0x41,0,0,0}, bad[] = {0x00,0xd8,0x61,0};
    assert(validPassword(ok, sizeof ok));
    assert(!validPassword(ok, 3) && !validPassword(ok, 6));
    assert(!validPassword(ok+6, 2));
    assert(!validPassword(nul, 4) && !validPassword(bad, 4));
    assert(!validPassword(nullptr, 2) && !validPassword(ok, 514));
    std::puts("OK: exact wire layout, ID binding, all 65536 lengths, UTF-16 checks");
}
