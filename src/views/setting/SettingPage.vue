<script setup lang="ts">
import { ref, reactive } from "vue";
import { useAsyncState, useHonoApi } from "@geektr.cloud/acrux-core";
import { client } from "@/utils/api";
import { Notice } from "@/components/acrux-ui/display";
import { PageEntry } from "@/components/acrux-ui/page";
import {
  Field,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
  FieldDescription,
} from "@/components/ui/field";
import { InputGroup, InputGroupInput } from "@/components/ui/input-group";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type { setting } from "@server/core/settings";
import PasskeySettings from "./PasskeySettings.vue";

const fetchSettings = useHonoApi(() => client.api.settings.$get());
const updateSettings = useHonoApi((json: Partial<setting.Settings>) =>
  client.api.settings.$put({ json }),
);

const form = reactive<
  Pick<
    setting.Settings,
    | "renew_window_ratio"
    | "log_retention_days"
    | "certificate_reclaim_wait_days"
  >
>({
  renew_window_ratio: "",
  log_retention_days: "",
  certificate_reclaim_wait_days: "",
});

const [, status, reload] = useAsyncState(
  async () => {
    const result = await fetchSettings();
    form.renew_window_ratio = result.renew_window_ratio;
    form.log_retention_days = result.log_retention_days;
    form.certificate_reclaim_wait_days = result.certificate_reclaim_wait_days;
    return result;
  },
  null,
  { immediate: true },
);

const saving = ref(false);
const saveError = ref<string | null>(null);

async function handleSave() {
  saving.value = true;
  saveError.value = null;
  try {
    const result = await updateSettings(form);
    form.renew_window_ratio = result.renew_window_ratio;
    form.log_retention_days = result.log_retention_days;
    form.certificate_reclaim_wait_days = result.certificate_reclaim_wait_days;
  } catch (e) {
    saveError.value = e instanceof Error ? e.message : String(e);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <PageEntry
    title="全局配置"
    description="管理通用配置与 Passkey 凭据"
    :loading="status.loading"
    :error="status.error"
    @retry="reload"
  >
    <Tabs
      default-value="general"
      :unmount-on-hide="false"
      class="w-full max-w-2xl"
    >
      <TabsList
        variant="line"
        aria-label="设置分类"
        class="max-w-full flex-nowrap"
      >
        <TabsTrigger value="general" class="flex-none px-3">通用</TabsTrigger>
        <TabsTrigger value="passkeys" class="flex-none px-3">
          Passkey
        </TabsTrigger>
      </TabsList>

      <TabsContent value="general">
        <form
          aria-labelledby="settings-form-title"
          class="pt-4"
          @submit.prevent="handleSave"
        >
          <FieldSet>
            <FieldLegend id="settings-form-title">通用配置</FieldLegend>
            <FieldGroup>
              <Field>
                <FieldLabel for="renew_window_ratio">续期窗口比例</FieldLabel>
                <InputGroup>
                  <InputGroupInput
                    id="renew_window_ratio"
                    v-model="form.renew_window_ratio"
                    name="renew_window_ratio"
                    placeholder="默认 0.66"
                    aria-describedby="renew-window-ratio-description"
                  />
                </InputGroup>
                <FieldDescription id="renew-window-ratio-description">
                  证书有效期达到此比例时触发续期。范围 0-1，留空使用默认值
                  0.66。
                </FieldDescription>
              </Field>
              <Field>
                <FieldLabel for="log_retention_days">日志保留天数</FieldLabel>
                <InputGroup>
                  <InputGroupInput
                    id="log_retention_days"
                    v-model="form.log_retention_days"
                    name="log_retention_days"
                    type="text"
                    inputmode="numeric"
                    pattern="[0-9]*"
                    placeholder="30"
                    aria-describedby="log-retention-days-description"
                  />
                </InputGroup>
                <FieldDescription id="log-retention-days-description">
                  默认 30 天，每 3 小时清理过期消费者操作日志。可填 1–3650
                  的正整数，留空使用默认值。
                </FieldDescription>
              </Field>
              <Field>
                <FieldLabel for="certificate_reclaim_wait_days"
                  >证书回收等待时间</FieldLabel
                >
                <InputGroup>
                  <InputGroupInput
                    id="certificate_reclaim_wait_days"
                    v-model="form.certificate_reclaim_wait_days"
                    name="certificate_reclaim_wait_days"
                    type="text"
                    inputmode="numeric"
                    pattern="[0-9]*"
                    placeholder="180"
                    aria-describedby="certificate-reclaim-wait-days-description"
                  />
                </InputGroup>
                <FieldDescription
                  id="certificate-reclaim-wait-days-description"
                >
                  默认 180 天，每 3 小时清理超过该期限未获取证书材料的证书。可填
                  1–3650 的正整数，留空使用默认值。
                </FieldDescription>
              </Field>
            </FieldGroup>
            <Notice v-if="saveError" tone="error" title="保存失败" class="mt-2">
              {{ saveError }}
            </Notice>
            <div class="mt-4 flex justify-end gap-2">
              <Button type="submit" :disabled="saving || status.loading">
                {{ saving ? "保存中..." : "保存" }}
              </Button>
            </div>
          </FieldSet>
        </form>
      </TabsContent>

      <TabsContent value="passkeys">
        <div class="pt-4">
          <PasskeySettings />
        </div>
      </TabsContent>
    </Tabs>
  </PageEntry>
</template>
