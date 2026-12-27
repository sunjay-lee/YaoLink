#pragma once
#include <new>
#include <windows.h>
#include "channel.hpp"
namespace yl {
inline constexpr UINT PollMessage = WM_APP + 91;

// A background thread does only local pipe I/O. It never gets an event sink,
// an interface pointer, or a password. The STA owning the provider receives a
// wakeup and consults the in-process ID, ignoring message parameters.
class Monitor {
    HANDLE stop = nullptr;
    HWND target = nullptr;
    HMODULE hold = nullptr;
    SRWLOCK lock = SRWLOCK_INIT;
    Id latest;
    LONG refs = 1;

    void release() {
        if (!InterlockedDecrement(&refs)) {
            if (stop) CloseHandle(stop);
            delete this;
        }
    }
    static DWORD WINAPI loop(void* context) {
        auto* self = static_cast<Monitor*>(context);
        HMODULE module = self->hold;
        Id last;
        while (WaitForSingleObject(self->stop, 0) == WAIT_TIMEOUT) {
            const Id current = Pipe().poll();
            if (!(last == current)) {
                AcquireSRWLockExclusive(&self->lock);
                self->latest = current;
                ReleaseSRWLockExclusive(&self->lock);
                if (WaitForSingleObject(self->stop, 0) == WAIT_OBJECT_0) break;
                if (PostMessageW(self->target, PollMessage, 0, 0)) last = current;
            }
            if (WaitForSingleObject(self->stop, 900) != WAIT_TIMEOUT) break;
        }
        self->release();
        FreeLibraryAndExitThread(module, 0);
    }
public:
    static Monitor* begin(HWND target) {
        auto* self = new (std::nothrow) Monitor;
        if (!self) return nullptr;
        self->target = target;
        self->stop = CreateEventW(nullptr, TRUE, FALSE, nullptr);
        if (!self->stop || !GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS,
                reinterpret_cast<LPCWSTR>(&loop), &self->hold)) {
            self->release();
            return nullptr;
        }
        InterlockedIncrement(&self->refs);
        HANDLE thread = CreateThread(nullptr, 0, loop, self, 0, nullptr);
        if (!thread) {
            FreeLibrary(self->hold);
            self->release();
            self->release();
            return nullptr;
        }
        CloseHandle(thread);
        return self;
    }
    Id current() {
        AcquireSRWLockShared(&lock);
        const Id id = latest;
        ReleaseSRWLockShared(&lock);
        return id;
    }
    void close() {
        SetEvent(stop);
        release();
    }
};
}
