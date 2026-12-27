#pragma once
#include <windows.h>
#include <sddl.h>
#include <credentialprovider.h>
#include <ntsecapi.h>
#include <wincred.h>
#include "channel.hpp"

namespace yl {
constexpr CLSID ClassId = {0x2aa7a276, 0x632c, 0x485d, {0x87,0xcd,0x6f,0xd9,0x4f,0xfc,0xb0,0x23}};
constexpr wchar_t RegistryPath[] = L"SOFTWARE\\YaoLink\\Unlock";

template<size_t N> bool regText(PCWSTR name, wchar_t (&out)[N]) {
    DWORD bytes = sizeof out;
    return RegGetValueW(HKEY_LOCAL_MACHINE, RegistryPath, name,
                        RRF_RT_REG_SZ | RRF_ZEROONFAILURE | RRF_SUBKEY_WOW6464KEY,
                        nullptr, out, &bytes) == ERROR_SUCCESS && out[0] &&
           bytes == (wcslen(out) + 1) * sizeof(wchar_t);
}

// The PC service also independently checks the target session. Do not trust an
// account name alone: a deleted/recreated account has a different SID.
struct Account {
    wchar_t sid[192]{};
    wchar_t user[257]{};
    wchar_t host[MAX_COMPUTERNAME_LENGTH+1]{};
    bool load() {
        DWORD n = ARRAYSIZE(host);
        if (!onConsole() || !GetComputerNameW(host, &n) ||
            !regText(L"UserSid", sid) || !regText(L"UserName", user)) return false;
        if (wcsncmp(sid, L"S-1-5-21-", 9) || wcspbrk(user, L"\\/")) return false;
        PSID native = nullptr;
        if (!ConvertStringSidToSidW(sid, &native)) return false;
        wchar_t actual[257]{}, domain[257]{};
        DWORD na = ARRAYSIZE(actual), nd = ARRAYSIZE(domain);
        SID_NAME_USE type = SidTypeUnknown;
        const bool ok = LookupAccountSidW(nullptr, native, actual, &na, domain, &nd, &type) &&
                        type == SidTypeUser && !_wcsicmp(actual, user) && !_wcsicmp(domain, host);
        LocalFree(native);
        return ok;
    }
    bool operator==(const Account& other) const {
        return !wcscmp(sid, other.sid) && !wcscmp(user, other.user) && !wcscmp(host, other.host);
    }
    bool listed(ICredentialProviderUserArray* users) const {
        DWORD count = 0;
        if (!users || FAILED(users->GetCount(&count))) return false;
        for (DWORD i = 0; i < count; ++i) {
            ICredentialProviderUser* entry = nullptr;
            if (FAILED(users->GetAt(i, &entry)) || !entry) continue;
            PWSTR value = nullptr;
            GUID authority{};
            const bool accepted = SUCCEEDED(entry->GetSid(&value)) && value &&
                !wcscmp(sid, value) && SUCCEEDED(entry->GetProviderID(&authority)) &&
                IsEqualGUID(authority, Identity_LocalUserProvider);
            CoTaskMemFree(value);
            entry->Release();
            if (accepted) return true;
        }
        return false;
    }
};

inline bool negotiate(ULONG& packageId) {
    HANDLE connection = nullptr;
    if (LsaConnectUntrusted(&connection) != 0) return false;
    char name[] = "Negotiate";
    LSA_STRING pkg{sizeof(name)-1, sizeof(name), name};
    NTSTATUS status = LsaLookupAuthenticationPackage(connection, &pkg, &packageId);
    LsaDeregisterLogonProcess(connection);
    return status == 0;
}

inline void appendString(UNICODE_STRING& dst, PCWSTR value, BYTE* base, size_t& offset) {
    size_t bytes = wcslen(value) * sizeof(wchar_t);
    dst.Length = dst.MaximumLength = static_cast<USHORT>(bytes);
    dst.Buffer = reinterpret_cast<PWSTR>(offset);
    memcpy(base + offset, value, bytes);
    offset += bytes;
}

// Only the protected form leaves this function. Winlogon supplies the LUID
// where applicable. The caller takes ownership of the COM-allocated packet.
inline bool serialize(const Account& account, CREDENTIAL_PROVIDER_USAGE_SCENARIO scenario,
                      Password& password, CREDENTIAL_PROVIDER_CREDENTIAL_SERIALIZATION& result) {
    Sensitive<wchar_t[2048]> protectedValue;
    DWORD available = ARRAYSIZE(protectedValue.data);
    const DWORD chars = static_cast<DWORD>(wcslen(password.data) + 1);
    if (!CredProtectW(FALSE, password.data, chars, protectedValue.data, &available, nullptr)) return false;
    SecureZeroMemory(password.data, sizeof password.data);
    ULONG package = 0;
    if (!negotiate(package)) return false;
    using Packet = KERB_INTERACTIVE_UNLOCK_LOGON;
    size_t bytes = sizeof(Packet) + sizeof(wchar_t) *
        (wcslen(account.host) + wcslen(account.user) + wcslen(protectedValue.data));
    auto* base = static_cast<BYTE*>(CoTaskMemAlloc(bytes));
    if (!base) return false;
    ZeroMemory(base, bytes);
    auto& body = reinterpret_cast<Packet*>(base)->Logon;
    body.MessageType = scenario == CPUS_UNLOCK_WORKSTATION ?
        KerbWorkstationUnlockLogon : KerbInteractiveLogon;
    size_t offset = sizeof(Packet);
    appendString(body.LogonDomainName, account.host, base, offset);
    appendString(body.UserName, account.user, base, offset);
    appendString(body.Password, protectedValue.data, base, offset);
    result = {package, ClassId, static_cast<ULONG>(bytes), base};
    return true;
}
}
