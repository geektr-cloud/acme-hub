<script setup lang="ts">
import type { HTMLAttributes } from "vue";
import { cn } from "cn";

defineOptions({
  inheritAttrs: false,
});

const props = defineProps<{
  class?: HTMLAttributes["class"];
}>();
</script>

<template>
  <div
    v-bind="$attrs"
    data-slot="table-container"
    class="relative w-full overflow-x-auto focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
  >
    <table
      data-slot="table"
      :class="cn('w-full caption-bottom text-xs', props.class)"
    >
      <slot />
    </table>
  </div>
</template>
