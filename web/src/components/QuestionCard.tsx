import { Checkbox, Label, Radio, TextInput } from "flowbite-react";
import type { Clarification } from "../api/generated";
import { type AnswerDraft, formatAnswer } from "../lib/clarifications";

export function QuestionCard({
  question,
  draft,
  editable,
  onChange,
}: {
  question: Clarification;
  draft?: AnswerDraft;
  editable?: boolean;
  onChange?: (draft: AnswerDraft) => void;
}) {
  const options = question.options ?? [];
  const current = draft ?? { optionIds: [], value: "", text: "" };

  return (
    <article className="border border-[#d7d0c4] bg-[#fffdf8] px-4 py-3">
      <p className="m-0">{question.prompt}</p>
      {question.status !== "open" ? (
        <p className="mt-2 mb-0 text-[#5c5348]">{formatAnswer(question)}</p>
      ) : null}
      {editable && question.status === "open" && onChange ? (
        <div className="mt-3 grid gap-3">
          {question.kind === "single_choice" || question.kind === "confirm" ? (
            <div className="grid gap-2">
              {(question.kind === "confirm" && options.length === 0
                ? [
                    { id: "yes", label: "Yes" },
                    { id: "no", label: "No" },
                  ]
                : options
              ).map((option) => (
                <label key={option.id} className="flex items-center gap-2">
                  <Radio
                    name={question.id}
                    checked={current.optionIds[0] === option.id}
                    onChange={() => onChange({ ...current, optionIds: [option.id] })}
                  />
                  <span>{option.label}</span>
                  {"url" in option && option.url ? (
                    <a href={option.url} target="_blank" rel="noreferrer" className="text-[#1c1915]">
                      Open
                    </a>
                  ) : null}
                </label>
              ))}
            </div>
          ) : null}
          {question.kind === "multi_choice" ? (
            <div className="grid gap-2">
              {options.map((option) => {
                const checked = current.optionIds.includes(option.id);
                return (
                  <label key={option.id} className="flex items-center gap-2">
                    <Checkbox
                      checked={checked}
                      onChange={() =>
                        onChange({
                          ...current,
                          optionIds: checked
                            ? current.optionIds.filter((id) => id !== option.id)
                            : [...current.optionIds, option.id],
                        })
                      }
                    />
                    <span>{option.label}</span>
                    {option.url ? (
                      <a href={option.url} target="_blank" rel="noreferrer" className="text-[#1c1915]">
                        Open
                      </a>
                    ) : null}
                  </label>
                );
              })}
            </div>
          ) : null}
          {question.kind === "date" ? (
            <TextInput
              type="date"
              value={current.value}
              onChange={(event) => onChange({ ...current, value: event.target.value })}
            />
          ) : null}
          {question.kind === "datetime" ? (
            <TextInput
              type="datetime-local"
              value={current.value}
              onChange={(event) => onChange({ ...current, value: event.target.value })}
            />
          ) : null}
          <div className="grid gap-1.5">
            <Label htmlFor={`answer-${question.id}`}>Answer in your own words</Label>
            <TextInput
              id={`answer-${question.id}`}
              value={current.text}
              onChange={(event) => onChange({ ...current, text: event.target.value })}
            />
          </div>
        </div>
      ) : null}
    </article>
  );
}
