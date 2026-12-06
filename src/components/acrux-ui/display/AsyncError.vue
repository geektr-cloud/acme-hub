<script setup lang="ts">
import type { HTMLAttributes } from "vue";
import { computed } from "vue";
import { RotateCcw } from "@lucide/vue";
import { cn } from "cn";
import { Button } from "../../ui/button";
import Notice from "./Notice.vue";

defineOptions({ name: "AsyncError", inheritAttrs: false });

const props = withDefaults(
  defineProps<{
    error?: unknown;
    title?: string;
    retryLabel?: string;
    class?: HTMLAttributes["class"];
  }>(),
  {
    error: undefined,
    title: "加载失败",
    retryLabel: "重试",
    class: undefined,
  },
);

const emit = defineEmits<{
  retry: [];
}>();

const errorMessage = computed(() => {
  if (props.error === undefined || props.error === null) return "";
  return props.error instanceof Error
    ? props.error.message
    : String(props.error);
});
</script>

<template>
  <Notice
    v-bind="$attrs"
    tone="error"
    data-slot="async-error"
    :title="title"
    :class="cn('min-w-0', props.class)"
  >
    <template v-if="errorMessage" #default>{{ errorMessage }}</template>
    <template #actions>
      <Button
        type="button"
        variant="secondary"
        size="sm"
        @click="emit('retry')"
      >
        <RotateCcw aria-hidden="true" />
        {{ retryLabel }}
      </Button>
    </template>
  </Notice>
</template>
