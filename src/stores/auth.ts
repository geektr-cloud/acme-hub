import {
  authenticatePasskey,
  getPasskeyStatus,
} from "@geektr.cloud/acrux-auth";
import { defineStore } from "pinia";
import { ref } from "vue";

export const useAuthStore = defineStore("auth", () => {
  const authenticated = ref(false);
  const ready = ref(false);
  const passkeyEnabled = ref<boolean | null>(null);
  const passkeyStatusLoading = ref(false);
  const passkeyStatusError = ref(false);
  let passkeyStatusRequestId = 0;

  async function refreshPasskeyStatus() {
    const requestId = ++passkeyStatusRequestId;
    passkeyStatusLoading.value = true;
    passkeyStatusError.value = false;
    try {
      const status = await getPasskeyStatus();
      if (requestId !== passkeyStatusRequestId) return;
      if (typeof status.enabled !== "boolean") {
        throw new Error("Invalid Passkey status response");
      }
      passkeyEnabled.value = status.enabled;
    } catch {
      if (requestId !== passkeyStatusRequestId) return;
      // 状态未知时不展示匿名注册入口，避免把传输错误误判为未配置。
      passkeyEnabled.value = null;
      passkeyStatusError.value = true;
    } finally {
      if (requestId === passkeyStatusRequestId) {
        passkeyStatusLoading.value = false;
      }
    }
  }

  // 原生公开请求不经过业务 API 的 401 拦截器，避免登录页重定向循环。
  async function restoreSession() {
    try {
      const res = await fetch("/api/auth/me", {
        headers: { accept: "application/json" },
      });
      const data = res.ok
        ? ((await res.json()) as { authenticated?: unknown })
        : undefined;
      authenticated.value = data?.authenticated === true;
    } catch {
      authenticated.value = false;
    }
  }

  async function check() {
    try {
      await Promise.all([restoreSession(), refreshPasskeyStatus()]);
    } finally {
      ready.value = true;
    }
  }

  async function loginWithPasskey() {
    const result = await authenticatePasskey();
    if (result.authenticated !== true) {
      throw new Error("Passkey authentication was not confirmed");
    }
    authenticated.value = true;
  }

  async function logout() {
    const res = await fetch("/api/auth/logout", { method: "POST" });
    if (!res.ok) throw new Error(`Logout failed with status ${res.status}`);
    authenticated.value = false;
  }

  return {
    authenticated,
    ready,
    passkeyEnabled,
    passkeyStatusLoading,
    passkeyStatusError,
    refreshPasskeyStatus,
    restoreSession,
    check,
    loginWithPasskey,
    logout,
  };
});
