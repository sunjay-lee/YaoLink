// Run as an ordinary user using the DLL beside this executable.
// No registration, account access, credentials or authentication attempts.
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <initguid.h>
#include <objbase.h>
#include <credentialprovider.h>
#include <cstdio>
#include <cstddef>
#include <wtsapi32.h>
// The paired service reads this prefix. Keep the Go and Windows layouts aligned.
static_assert(offsetof(WTSINFOEXW, Data) == 8);
static_assert(offsetof(WTSINFOEX_LEVEL1_W, SessionFlags) == 8);
static_assert(offsetof(WTSINFOEX_LEVEL1_W, UserName) == 78);
static_assert(offsetof(WTSINFOEX_LEVEL1_W, DomainName) == 120);
static_assert(WTSSessionInfoEx == 25 && WTS_SESSIONSTATE_LOCK == 0);
#include <cwchar>
#include <cstring>
#define CHECK(c) do { if (!(c)) { std::fprintf(stderr,"Failed at line %d: %s\n",__LINE__,#c); return 1; } } while (0)

template<typename T> static T load(HMODULE image, const char* name) {
    FARPROC value = GetProcAddress(image, name);
    T target = nullptr;
    static_assert(sizeof(target) == sizeof(value));
    std::memcpy(&target, &value, sizeof target);
    return target;
}

int main() {
    using Get = HRESULT (WINAPI*)(REFCLSID, REFIID, void**);
    using CanUnload = HRESULT (WINAPI*)();
    constexpr CLSID id = {0x2aa7a276, 0x632c, 0x485d, {0x87,0xcd,0x6f,0xd9,0x4f,0xfc,0xb0,0x23}};
    wchar_t path[32768]{};
    DWORD n = GetModuleFileNameW(nullptr, path, ARRAYSIZE(path));
    CHECK(n && n < ARRAYSIZE(path) - 24);
    auto* sep = wcsrchr(path, L'\\');
    CHECK(sep);
    wcscpy(sep+1, L"YaoLinkProvider.dll");
    CHECK(SUCCEEDED(CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED)));
    HMODULE image = LoadLibraryExW(path, nullptr, LOAD_LIBRARY_SEARCH_SYSTEM32);
    CHECK(image);
    auto get = load<Get>(image, "DllGetClassObject");
    auto unload = load<CanUnload>(image, "DllCanUnloadNow");
    CHECK(get && unload && unload() == S_OK);
    IClassFactory* factory = nullptr;
    CHECK(get(CLSID{}, IID_IClassFactory, reinterpret_cast<void**>(&factory)) == CLASS_E_CLASSNOTAVAILABLE);
    CHECK(!factory);
    CHECK(get(id, IID_IClassFactory, reinterpret_cast<void**>(&factory)) == S_OK && factory);
    CHECK(unload() == S_FALSE);
    const CREDENTIAL_PROVIDER_USAGE_SCENARIO cases[] = {CPUS_LOGON, CPUS_UNLOCK_WORKSTATION,
        CPUS_CREDUI, CPUS_CHANGE_PASSWORD, CPUS_PLAP, CPUS_INVALID};
    for (auto usage : cases) {
        ICredentialProvider* cp = nullptr;
        CHECK(SUCCEEDED(factory->CreateInstance(nullptr,IID_ICredentialProvider,reinterpret_cast<void**>(&cp))) && cp);
        ICredentialProviderFilter* filter = nullptr;
        CHECK(cp->QueryInterface(IID_ICredentialProviderFilter, reinterpret_cast<void**>(&filter)) == E_NOINTERFACE);
        ICredentialProviderSetUserArray* array = nullptr;
        CHECK(cp->QueryInterface(IID_ICredentialProviderSetUserArray, reinterpret_cast<void**>(&array)) == S_OK && array);
        CHECK(array->Release() == 1);
        HRESULT result = cp->SetUsageScenario(usage, 0);
        bool accepted = usage == CPUS_LOGON || usage == CPUS_UNLOCK_WORKSTATION;
        CHECK(result == (accepted ? S_OK : E_NOTIMPL));
        if (accepted) {
            DWORD count = 0, selected = 0;
            BOOL automatic = TRUE;
            CHECK(cp->GetCredentialCount(&count, &selected, &automatic) == S_OK);
            CHECK(count == 0 && selected == CREDENTIAL_PROVIDER_NO_DEFAULT && !automatic);
            ICredentialProviderCredential* tile = nullptr;
            CHECK(FAILED(cp->GetCredentialAt(0, &tile)) && !tile);
            CHECK(cp->GetFieldDescriptorCount(&count) == S_OK && count == 4);
            for (DWORD i = 0; i < count; ++i) {
                CREDENTIAL_PROVIDER_FIELD_DESCRIPTOR* field = nullptr;
                CHECK(cp->GetFieldDescriptorAt(i, &field) == S_OK && field);
                CHECK(field->dwFieldID == i && field->pszLabel && field->pszLabel[0]);
                CHECK(field->cpft != CPFT_EDIT_TEXT && field->cpft != CPFT_PASSWORD_TEXT);
                CoTaskMemFree(field->pszLabel);
                CoTaskMemFree(field);
            }
        }
        CHECK(cp->Release() == 0);
    }
    CHECK(factory->Release() == 0);
    CHECK(unload() == S_OK && FreeLibrary(image));
    CoUninitialize();
    std::puts("PASS: provider COM registration-free smoke test. No logon attempted.");
    return 0;
}
