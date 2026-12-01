import type { AsyncStatus } from "@acrux/core";

export type ValidateForm = () => boolean | Promise<boolean>;
export type SubmitForm = () => unknown | Promise<unknown>;

export type FormSubmissionResult =
  { type: "success" } | { type: "invalid" } | { type: "error"; error: unknown };

/** 本地 pending 覆盖校验阶段，外部 loading 覆盖实际提交阶段。 */
export const canSubmitForm = (pending: boolean, loading: boolean) =>
  !pending && !loading;

/** 只有校验通过、提交完成且 status.error 为空时才允许关闭。 */
export const runFormSubmission = async (
  status: Pick<AsyncStatus, "error">,
  validate: ValidateForm | undefined,
  submit: SubmitForm,
): Promise<FormSubmissionResult> => {
  try {
    if (validate && !(await validate())) return { type: "invalid" };
    await submit();
    // useAsyncState 会吞掉异常并写入 status.error；抛出异常则由这里转为失败结果。
    if (status.error) return { type: "error", error: status.error };
    return { type: "success" };
  } catch (error) {
    return { type: "error", error };
  }
};
