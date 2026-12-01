<script setup lang="ts">
import type { HTMLAttributes } from "vue";
import { computed, ref } from "vue";
import { cn } from "cn";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/acrux-ui/base";
import { Trash } from "@lucide/vue";
import ConfirmPopover from "./ConfirmPopover.vue";
import type { Removal } from "@acrux/core";

defineOptions({ name: "RemovalButton", inheritAttrs: false });

const props = withDefaults(
  defineProps<{
    label?: string;
    message: string;
    ctx: Removal<unknown>;
    triggerLabel?: string;
    confirmLabel?: string;
    cancelLabel?: string;
    errorText?: string;
    class?: HTMLAttributes["class"];
  }>(),
  {
    label: undefined,
    triggerLabel: "删除",
    confirmLabel: "确认删除",
    cancelLabel: "取消",
    errorText: undefined,
    class: undefined,
  },
);

const emit = defineEmits<{ (e: "removed"): void }>();
const open = ref(false);
// 空字符串 label 不产生可见文本，仍需 aria-label 兜底。
const hasVisibleLabel = computed(() => Boolean(props.label));
</script>

<template>
  <ConfirmPopover
    v-model:open="open"
    :message="message"
    :ctx="ctx"
    :confirm-label="confirmLabel"
    :cancel-label="cancelLabel"
    :error-text="errorText"
    @removed="emit('removed')"
  >
    <template #trigger>
      <Button
        type="button"
        variant="destructive"
        data-slot="removal-button"
        :aria-label="hasVisibleLabel ? undefined : triggerLabel"
        :title="hasVisibleLabel ? undefined : triggerLabel"
        :class="cn('cursor-pointer', props.class)"
        v-bind="$attrs"
      >
        <Icon :icon="Trash" />
        <slot>{{ label }}</slot>
      </Button>
    </template>
  </ConfirmPopover>
</template>
