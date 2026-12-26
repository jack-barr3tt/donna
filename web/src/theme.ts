import { createTheme } from "flowbite-react";

const field =
  "rounded-none border-[#c4bbae] bg-[#fffdf8] text-[#1c1915] placeholder:text-[#5c5348]/70 focus:border-[#1c1915] focus:ring-0";

export const theme = createTheme({
  badge: {
    root: {
      base: "inline-flex h-fit w-fit items-center gap-1.5 rounded-none border bg-transparent font-normal",
      color: {
        gray: "border-[#c4bbae] bg-transparent text-[#1c1915]",
      },
      size: {
        xs: "px-2 py-0.5 text-xs",
        sm: "px-2.5 py-0.5 text-sm",
      },
    },
    icon: {
      off: "",
      on: "",
      size: {
        xs: "h-1.5 w-1.5",
        sm: "h-2 w-2",
      },
    },
  },
  alert: {
    base: "flex flex-col gap-2 p-0 text-base",
    rounded: "rounded-none",
    color: {
      failure: "border-0 bg-transparent text-[#1c1915]",
      success: "border-0 bg-transparent text-[#1c1915]",
      info: "border-0 bg-transparent text-[#1c1915]",
    },
  },
  button: {
    base: "rounded-none font-[inherit] focus:ring-2 focus:ring-[#1c1915]/30",
    size: {
      xs: "h-8 w-8 p-0 text-base",
      md: "px-[0.8rem] py-[0.4rem] text-base",
    },
    color: {
      default:
        "border border-[#1c1915] bg-[#1c1915] text-[#f4f0e8] hover:bg-[#3a342c] focus:ring-[#1c1915]/30",
      light:
        "border border-[#1c1915] bg-transparent text-[#1c1915] hover:bg-[#efeae1] focus:ring-[#1c1915]/30",
      alternative:
        "border border-[#c4bbae] bg-transparent text-[#1c1915] hover:bg-[#efeae1] focus:ring-[#1c1915]/20",
    },
  },
  card: {
    root: {
      base: "flex rounded-none border-0 bg-transparent text-inherit shadow-none",
      children: "flex h-full flex-col gap-4 p-0",
    },
  },
  checkbox: {
    base: "rounded-none border-[#c4bbae] bg-[#fffdf8]",
    color: {
      default: "text-[#1c1915] focus:ring-[#1c1915]",
    },
  },
  fileInput: {
    base: "rounded-none font-[inherit]",
    colors: {
      gray: field,
    },
  },
  label: {
    root: {
      base: "text-base font-normal",
      colors: {
        default: "text-[#1c1915]",
      },
    },
  },
  modal: {
    root: {
      show: {
        on: "flex bg-[#1c1915]/40",
      },
    },
    content: {
      inner:
        "relative flex max-h-[90dvh] flex-col rounded-none border border-[#d7d0c4] bg-[#fffdf8] text-[#1c1915] shadow-none",
    },
    header: {
      base: "flex items-start justify-between rounded-none border-b border-[#d7d0c4] p-5",
      title: "text-xl font-medium text-[#1c1915]",
      close: {
        base: "ms-auto inline-flex items-center rounded-none bg-transparent p-1.5 text-sm text-[#5c5348] hover:bg-[#efeae1] hover:text-[#1c1915]",
      },
    },
    body: {
      base: "flex-1 overflow-auto p-6 text-[#1c1915]",
    },
    footer: {
      base: "flex items-center gap-2 rounded-none border-t border-[#d7d0c4] p-6",
    },
  },
  navbar: {
    root: {
      base: "border-b border-[#d7d0c4] bg-[#efeae1] px-5 py-4",
      inner: {
        base: "mx-auto flex w-full max-w-6xl flex-wrap items-baseline gap-x-6 gap-y-4",
      },
    },
    brand: {
      base: "m-0 font-[inherit] text-xl tracking-[0.04em] text-[#1c1915] no-underline",
    },
    collapse: {
      base: "w-full md:block md:w-auto",
      list: "m-0 flex list-none flex-wrap gap-x-4 gap-y-3 p-0",
    },
    link: {
      base: "block py-0 pr-0 pl-0 no-underline md:p-0",
      active: {
        on: "bg-transparent text-[#1c1915] underline underline-offset-4 md:bg-transparent md:text-[#1c1915]",
        off: "text-[#5c5348] hover:text-[#1c1915]",
      },
    },
    toggle: {
      base: "inline-flex rounded-none p-2 text-[#1c1915] hover:bg-[#e4ddd2] focus:ring-2 focus:ring-[#1c1915]/30 md:hidden",
    },
  },
  select: {
    field: {
      base: "relative w-auto",
      select: {
        base: "w-full min-w-[13rem]",
        sizes: {
          md: "py-2.5 pr-10 pl-2.5 text-sm",
        },
        withAddon: { off: "rounded-none" },
        colors: { gray: field },
      },
    },
  },
  textInput: {
    field: {
      icon: {
        base: "pointer-events-none absolute inset-y-0 left-0 flex items-center pl-2.5",
        svg: "h-5 w-5 text-[#5c5348]",
      },
      input: {
        base: "font-[inherit]",
        sizes: {
          sm: "h-9 px-2 py-0 text-sm",
          md: "px-[0.55rem] py-[0.45rem] text-base",
          lg: "px-3 py-2 text-base",
        },
        withIcon: {
          on: "pl-9",
          off: "",
        },
        withAddon: { off: "rounded-none" },
        colors: { gray: field },
      },
    },
  },
  toggleSwitch: {
    root: {
      base: "group flex items-center rounded-none focus:outline-none",
      active: {
        on: "cursor-pointer",
        off: "cursor-not-allowed opacity-50",
      },
      label: "ms-3 text-start text-base font-normal text-[#1c1915]",
    },
    toggle: {
      base: "relative rounded-none bg-[#d7d0c4] after:absolute after:rounded-none after:border after:border-[#1c1915] after:bg-[#fffdf8] after:transition-all",
      checked: {
        on: "after:translate-x-full after:border-[#1c1915] rtl:after:-translate-x-full",
        off: "bg-[#d7d0c4] after:border-[#1c1915]",
        color: {
          default: "bg-[#1c1915] group-focus:ring-2 group-focus:ring-[#1c1915]/30",
        },
      },
      sizes: {
        md: "h-5 w-8 min-w-8 after:top-1 after:left-1 after:h-3 after:w-3",
      },
    },
  },
  textarea: {
    base: "rounded-none font-[inherit]",
    colors: {
      gray: field,
    },
  },
  accordion: {
    root: {
      base: "divide-y divide-[#d7d0c4] border-[#d7d0c4]",
      flush: {
        off: "rounded-none border",
        on: "border-b",
      },
    },
    content: {
      base: "p-3 first:rounded-none last:rounded-none",
    },
    title: {
      arrow: {
        base: "h-5 w-5 shrink-0",
        open: {
          off: "",
          on: "rotate-180",
        },
      },
      base: "flex w-full items-center justify-between px-3 py-2 text-left font-normal text-[#1c1915] first:rounded-none last:rounded-none",
      flush: {
        off: "hover:bg-[#efeae1] focus:ring-2 focus:ring-[#1c1915]/30",
        on: "bg-transparent",
      },
      heading: "m-0 font-normal",
      open: {
        off: "text-[#1c1915]",
        on: "bg-[#efeae1] text-[#1c1915]",
      },
    },
  },
  hr: {
    text: {
      base: "relative mb-4 inline-flex w-full items-center justify-center",
      hrLine: "my-4 h-px w-full border-0 bg-[#d7d0c4]",
      text: "absolute left-1/2 -translate-x-1/2 bg-[#f4f0e8] px-3 text-sm text-[#5c5348]",
    },
  },
});
