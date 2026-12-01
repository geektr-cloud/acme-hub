import { createRouter, createWebHistory } from "vue-router";
import { useAuthStore } from "@/stores/auth";

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: "/login",
      name: "login",
      component: () => import("../views/auth/LoginPage.vue"),
      meta: { public: true },
    },
    {
      path: "/",
      redirect: "/consumers",
    },
    {
      path: "/certificates",
      name: "certificates",
      component: () => import("../views/certificate/CertificatePage.vue"),
    },
    {
      path: "/certificates/:id",
      name: "certificate-detail",
      component: () => import("../views/certificate/CertificateDetailPage.vue"),
    },
    {
      path: "/consumers",
      name: "consumers",
      component: () => import("../views/consumer/ConsumerPage.vue"),
    },
    {
      path: "/consumers/:id",
      name: "consumer-detail",
      component: () => import("../views/consumer/ConsumerDetailPage.vue"),
    },
    {
      path: "/acme-accounts",
      name: "acme-accounts",
      component: () => import("../views/acme-account/AcmeAccountPage.vue"),
    },
    {
      path: "/acme-accounts/:id",
      name: "acme-account-detail",
      component: () =>
        import("../views/acme-account/AcmeAccountDetailPage.vue"),
    },
    {
      path: "/dns-credentials",
      name: "dns-credentials",
      component: () => import("../views/dns-credential/DnsCredentialPage.vue"),
    },
    {
      path: "/dns-credentials/:id",
      name: "dns-credential-detail",
      component: () =>
        import("../views/dns-credential/DnsCredentialDetailPage.vue"),
    },
    {
      path: "/domains",
      name: "domains",
      component: () => import("../views/domain/DomainPage.vue"),
    },
    {
      path: "/domains/:id",
      name: "domain-detail",
      component: () => import("../views/domain/DomainDetailPage.vue"),
    },
    {
      path: "/settings",
      name: "settings",
      component: () => import("../views/setting/SettingPage.vue"),
    },
    {
      path: "/logs",
      name: "logs",
      component: () => import("../views/log/LogPage.vue"),
    },
  ],
});

router.beforeEach(async (to) => {
  if (to.meta.public) return true;
  const auth = useAuthStore();
  if (!auth.ready) await auth.check();
  if (!auth.authenticated) {
    return { name: "login", query: { next: to.fullPath } };
  }
  return true;
});

export default router;
