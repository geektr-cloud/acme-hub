<script setup lang="ts">
import { computed, useId } from "vue";
import { Text } from "../base";
import { Button } from "../../ui/button";
import { Card } from "../../ui/card";
import { Input } from "../../ui/input";
import { Label } from "../../ui/label";
import type {
  AuthLoginEmits,
  AuthLoginProps,
  AuthLoginSlots,
  AuthLoginSubmitPayload,
} from "./types";
import AuthError from "./AuthError.vue";

const props = withDefaults(defineProps<AuthLoginProps>(), {
  username: "",
  password: "",
  loading: false,
  disabled: false,
  error: null,
  title: "登录",
  description: "使用用户名和密码登录",
  usernameLabel: "用户名",
  passwordLabel: "密码",
  submitLabel: "登录",
  loadingLabel: "登录中…",
  providersLabel: "或使用第三方账号",
  separatorLabel: "或",
  name: "auth",
  providers: () => [],
});

const emit = defineEmits<AuthLoginEmits>();
defineSlots<AuthLoginSlots>();

const username = defineModel<string>("username", { default: "" });
const password = defineModel<string>("password", { default: "" });

const uid = useId();
const usernameId = computed(() => `${props.name}-${uid}-username`);
const passwordId = computed(() => `${props.name}-${uid}-password`);
const errorId = computed(() => `${props.name}-${uid}-error`);
const errorMessage = computed(() => props.error ?? "");
const isBusy = computed(() => props.loading || props.disabled);

let submitLock = false;

const setUsername = (value: string) => {
  username.value = value;
};

const setPassword = (value: string) => {
  password.value = value;
};

const handleSubmit = () => {
  if (submitLock || isBusy.value) return;
  if (!username.value || !password.value) return;

  submitLock = true;
  const payload: AuthLoginSubmitPayload = {
    username: username.value,
    password: password.value,
  };
  emit("submit", payload);
  // 父组件通常立刻把 loading 设为 true；这个锁只挡住同一事件循环内的重复提交。
  setTimeout(() => {
    submitLock = false;
  }, 0);
};
</script>

<template>
  <div data-slot="auth-login" class="w-full">
    <slot name="before" />

    <Card data-slot="card" class="gap-0 p-5">
      <slot name="header">
        <header data-slot="header" class="space-y-1">
          <slot name="title">
            <Text variant="h1">{{ title }}</Text>
          </slot>
          <slot name="description">
            <Text v-if="description" variant="lead">{{ description }}</Text>
          </slot>
        </header>
      </slot>

      <AuthError
        :id="errorId"
        :message="errorMessage"
        :class="errorMessage ? 'mt-4' : undefined"
      >
        <template v-if="$slots.error" #default="{ message }">
          <slot name="error" :message="message" />
        </template>
      </AuthError>

      <slot name="before-form" />

      <form
        data-slot="form"
        class="mt-4 grid gap-3"
        :aria-busy="isBusy || undefined"
        @submit.prevent="handleSubmit"
      >
        <slot
          name="username"
          :id="usernameId"
          :field-name="name"
          :value="username"
          :set-value="setUsername"
          :disabled="isBusy"
          :invalid="Boolean(errorMessage)"
        >
          <div data-slot="username-field">
            <Label :for="usernameId">{{ usernameLabel }}</Label>
            <Input
              :id="usernameId"
              v-model="username"
              :name="`${name}-username`"
              :disabled="isBusy"
              :aria-invalid="errorMessage ? 'true' : undefined"
              :aria-describedby="errorMessage ? errorId : undefined"
              type="text"
              autocomplete="username"
              autocapitalize="none"
              spellcheck="false"
              required
              class="mt-1.5"
            />
          </div>
        </slot>

        <slot
          name="password"
          :id="passwordId"
          :field-name="name"
          :value="password"
          :set-value="setPassword"
          :disabled="isBusy"
          :invalid="Boolean(errorMessage)"
        >
          <div data-slot="password-field">
            <Label :for="passwordId">{{ passwordLabel }}</Label>
            <Input
              :id="passwordId"
              v-model="password"
              :name="`${name}-password`"
              :disabled="isBusy"
              :aria-invalid="errorMessage ? 'true' : undefined"
              :aria-describedby="errorMessage ? errorId : undefined"
              type="password"
              autocomplete="current-password"
              required
              class="mt-1.5"
            />
          </div>
        </slot>

        <slot name="userpass" :loading="loading" :disabled="isBusy" />

        <slot name="userpass-actions" :loading="loading" :disabled="isBusy">
          <Button
            data-slot="submit"
            type="submit"
            :disabled="isBusy"
            class="w-full"
          >
            {{ loading ? loadingLabel : submitLabel }}
          </Button>
        </slot>
      </form>

      <slot name="after-form" />

      <section
        v-if="providers.length > 0"
        data-slot="providers"
        class="mt-5"
        :aria-label="providersLabel"
      >
        <slot name="separator">
          <div
            data-slot="separator"
            class="flex items-center gap-3"
            role="separator"
            aria-orientation="horizontal"
          >
            <span class="h-px flex-1 bg-border" aria-hidden="true" />
            <Text
              as="span"
              variant="small"
              class="uppercase tracking-wide text-muted-foreground"
            >
              {{ separatorLabel }}
            </Text>
            <span class="h-px flex-1 bg-border" aria-hidden="true" />
          </div>
        </slot>

        <slot name="providers">
          <Text
            variant="list"
            data-slot="provider-list"
            role="list"
            class="mt-3 ml-0 grid list-none gap-2 [&>li]:mt-0"
          >
            <li v-for="(provider, index) in providers" :key="provider.id">
              <slot name="provider" :provider="provider" :index="index">
                <Button as-child variant="outline" class="w-full">
                  <a :href="provider.href" data-slot="provider-link">
                    <svg
                      aria-hidden="true"
                      class="size-3.5"
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      stroke-width="2"
                      stroke-linecap="square"
                    >
                      <path d="M7 17 17 7M9 7h8v8" />
                    </svg>
                    <Text as="span">{{ provider.label }}</Text>
                  </a>
                </Button>
              </slot>
            </li>
          </Text>
        </slot>
      </section>

      <slot name="footer" />
    </Card>

    <slot name="after" />
  </div>
</template>
