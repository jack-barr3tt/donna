import type { Question } from "../api/generated";

export type AnswerDraft = {
  optionIds: string[];
  value: string;
  text: string;
};

export function emptyDraft(): AnswerDraft {
  return { optionIds: [], value: "", text: "" };
}

export function draftHasContent(draft: AnswerDraft): boolean {
  return draft.optionIds.length > 0 || draft.value.trim() !== "" || draft.text.trim() !== "";
}

export function formatAnswer(question: Question): string {
  const answer = question.answer;
  if (!answer) {
    return question.status;
  }
  if (answer.skipped) {
    return "Skipped";
  }
  const parts: string[] = [];
  if (answer.option_ids.length > 0) {
    parts.push(
      answer.option_ids
        .map((id) => question.options?.find((option) => option.id === id)?.label ?? id)
        .join(", "),
    );
  }
  if (answer.value) {
    parts.push(answer.value);
  }
  if (answer.text) {
    parts.push(answer.text);
  }
  return parts.join(" · ") || "Answered";
}

export function answerPayload(
  question: Question,
  draft: AnswerDraft,
): {
  id: string;
  question_id: string;
  option_ids?: string[];
  value?: string;
  text?: string;
  skipped?: boolean;
  answered_at: string;
} {
  return {
    id: crypto.randomUUID(),
    question_id: question.id,
    option_ids: draft.optionIds.length > 0 ? draft.optionIds : undefined,
    value: draft.value.trim() || undefined,
    text: draft.text.trim() || undefined,
    answered_at: new Date().toISOString(),
  };
}

export function skipPayload(question: Question): {
  id: string;
  question_id: string;
  skipped: boolean;
  answered_at: string;
} {
  return {
    id: crypto.randomUUID(),
    question_id: question.id,
    skipped: true,
    answered_at: new Date().toISOString(),
  };
}

export function openQuestions(questions: Question[]): Question[] {
  return questions.filter((question) => question.status === "open");
}

export function isAnythingElse(question: Question): boolean {
  return question.kind === "free_text" && question.prompt === "Anything else?";
}

export function questionRejection(reason: string | undefined): string {
  switch (reason) {
    case "invalid_state":
      return "This question can no longer be answered.";
    case "unknown_reference":
      return "This question was not found.";
    case "validation":
      return "The answer was invalid.";
    default:
      return reason ? `The server rejected the change (${reason}).` : "The server rejected the change.";
  }
}
