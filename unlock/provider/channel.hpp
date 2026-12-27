#pragma once
#include "wire.hpp"
#include <windows.h>
#include <winsvc.h>

namespace yl {
template<typename T> struct Sensitive {
    T data{};
    ~Sensitive() { SecureZeroMemory(&data, sizeof(data)); }
    Sensitive() = default;
    Sensitive(const Sensitive&) = delete;
    Sensitive& operator=(const Sensitive&) = delete;
};
using Password = Sensitive<wchar_t[257]>;

inline bool onConsole() {
    DWORD session = 0;
    return ProcessIdToSessionId(GetCurrentProcessId(), &session) && session &&
           session != 0xffffffff && session == WTSGetActiveConsoleSessionId() &&
           !GetSystemMetrics(SM_REMOTESESSION);
}

inline bool expectedServer(HANDLE client) {
    ULONG pid = 0;
    if (!GetNamedPipeServerProcessId(client, &pid) || !pid) return false;
    SC_HANDLE scm = OpenSCManagerW(nullptr, nullptr, SC_MANAGER_CONNECT);
    if (!scm) return false;
    SC_HANDLE service = OpenServiceW(scm, L"YaoLinkUnlock", SERVICE_QUERY_STATUS);
    CloseServiceHandle(scm);
    if (!service) return false;
    SERVICE_STATUS_PROCESS status{};
    DWORD bytes = 0;
    const bool fromService = QueryServiceStatusEx(service, SC_STATUS_PROCESS_INFO,
        reinterpret_cast<BYTE*>(&status), sizeof status, &bytes) &&
        status.dwCurrentState == SERVICE_RUNNING && status.dwProcessId == pid &&
        (status.dwServiceType & SERVICE_WIN32_OWN_PROCESS);
    CloseServiceHandle(service);
    return fromService;
}

// All completions (including cancelled ones) are drained before releasing
// OVERLAPPED or returning the caller's buffers.
class Pipe {
    HANDLE stream = INVALID_HANDLE_VALUE;
    HANDLE event = nullptr;
    ULONGLONG deadline = 0;
    bool transfer(bool write, void* data, DWORD bytes) {
        auto* at = static_cast<BYTE*>(data);
        while (bytes) {
            const ULONGLONG now = GetTickCount64();
            if (now >= deadline) return false;
            OVERLAPPED task{};
            task.hEvent = event;
            ResetEvent(event);
            DWORD n = 0;
            BOOL complete = write ? WriteFile(stream, at, bytes, &n, &task)
                                  : ReadFile(stream, at, bytes, &n, &task);
            if (!complete) {
                if (GetLastError() != ERROR_IO_PENDING) return false;
                if (WaitForSingleObject(event, DWORD(deadline - now)) != WAIT_OBJECT_0) {
                    CancelIoEx(stream, &task);
                    GetOverlappedResult(stream, &task, &n, TRUE);
                    return false;
                }
                if (!GetOverlappedResult(stream, &task, &n, FALSE)) return false;
            }
            if (!n || n > bytes) return false;
            bytes -= n;
            at += n;
        }
        return true;
    }
    bool exchange(const Id* claim, Reply& reply) {
        if (!onConsole()) return false;
        constexpr PCWSTR path = LR"(\\.\pipe\YaoLinkUnlock.v1)";
        // The service has a single pipe instance. A claim can race its
        // DisconnectNamedPipe after our last poll, before any claim was sent.
        for (int attempt = 0; attempt < 2; ++attempt) {
            stream = CreateFileW(path, GENERIC_READ | GENERIC_WRITE,
                0, nullptr, OPEN_EXISTING, FILE_FLAG_OVERLAPPED | SECURITY_SQOS_PRESENT |
                SECURITY_IDENTIFICATION, nullptr);
            if (stream != INVALID_HANDLE_VALUE || GetLastError() != ERROR_PIPE_BUSY ||
                attempt || !WaitNamedPipeW(path, 80)) break;
        }
        if (stream == INVALID_HANDLE_VALUE || !expectedServer(stream)) return false;
        event = CreateEventW(nullptr, TRUE, FALSE, nullptr);
        if (!event) return false;
        deadline = GetTickCount64() + 350;
        Request req(claim);
        return transfer(true, req.data, sizeof req.data) &&
               transfer(false, reply.data, sizeof reply.data);
    }
public:
    Pipe() = default;
    Pipe(const Pipe&) = delete;
    Pipe& operator=(const Pipe&) = delete;
    ~Pipe() {
        if (stream != INVALID_HANDLE_VALUE) CloseHandle(stream);
        if (event) CloseHandle(event);
    }
    Id poll() {
        Reply reply;
        return exchange(nullptr, reply) && reply.pollValid() ? reply.id() : Id{};
    }
    bool take(const Id& id, Password& password) {
        Reply reply;
        return id.valid() && exchange(&id, reply) && reply.claimValid(id) &&
               transfer(false, password.data, reply.length()) &&
               validPassword(password.data, reply.length());
    }
};
}
