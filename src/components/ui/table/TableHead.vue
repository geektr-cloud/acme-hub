<script setup lang="ts">
import type { HTMLAttributes, ThHTMLAttributes } from "vue";
import { cn } from "cn";

const props = withDefaults(
  defineProps<{
    class?: HTMLAttributes["class"];
    scope?: ThHTMLAttributes["scope"];
  }>(),
  {
    scope: "col",
  },
);
</script>

<template>
  <th
    data-slot="table-head"
    :scope="scope"
    :class="
      cn(
        'text-foreground h-10 px-2 text-left align-middle font-medium whitespace-nowrap [&:has([role=checkbox])]:pr-0',
        props.class,
      )
    "
  >
    <slot />
  </th>
</template>
