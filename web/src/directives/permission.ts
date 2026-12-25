import type { Directive } from 'vue';

import { useAuthStore } from '@/store/auth';

/**
 * v-permission="'code'" or v-permission="['code-a', 'code-b']"
 * Removes the element when the current user holds none of the codes.
 */
export const permission: Directive<HTMLElement, string | string[]> = {
  mounted(el, binding) {
    if (!binding.value) {
      return;
    }
    const auth = useAuthStore();
    const codes = Array.isArray(binding.value) ? binding.value : [binding.value];
    const allowed = codes.some((code) => auth.can(code));
    if (!allowed) {
      el.parentNode?.removeChild(el);
    }
  },
};
