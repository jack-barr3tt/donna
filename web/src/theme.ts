import { createTheme } from "flowbite-react";

const field =
  "rounded-none border-[#c4bbae] bg-[#fffdf8] text-[#1c1915] placeholder:text-[#5c5348]/70 focus:border-[#1c1915] focus:ring-0";

export const theme = createTheme({
  badge: {
    root: {
      base: "inline-flex h-fit w-fit items-center gap-1.5 rounded-none border bg-transparent font-normal",
      color: {
        gray: "border-[#c4bbae] bg-transparent text-[#1c1915]",
        dark: "border-[#1c1915] bg-[#1c1915] text-[#f4f0e8] hover:bg-[#1c1915]",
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
  spinner: {
    base: "inline animate-spin text-[#d7d0c4] motion-reduce:animate-none",
    color: {
      default: "fill-[#5c5348]",
      failure: "fill-[#8b3a3a]",
      gray: "fill-[#5c5348]",
      info: "fill-[#5c5348]",
      pink: "fill-[#5c5348]",
      purple: "fill-[#5c5348]",
      success: "fill-[#5c5348]",
      warning: "fill-[#5c5348]",
    },
    light: {
      off: {
        base: "",
        color: {
          default: "",
          failure: "",
          gray: "",
          info: "",
          pink: "",
          purple: "",
          success: "",
          warning: "",
        },
      },
      on: {
        base: "",
        color: {
          default: "",
          failure: "",
          gray: "",
          info: "",
          pink: "",
          purple: "",
          success: "",
          warning: "",
        },
      },
    },
    size: {
      xs: "h-3 w-3",
      sm: "h-4 w-4",
      md: "h-6 w-6",
      lg: "h-8 w-8",
      xl: "h-10 w-10",
    },
  },
  clipboard: {
    button: {
      base: "inline-flex items-center justify-center rounded-none border border-[#1c1915] bg-transparent px-[0.8rem] py-[0.4rem] font-[inherit] text-[#1c1915] hover:bg-[#efeae1] focus:ring-2 focus:ring-[#1c1915]/30 disabled:cursor-not-allowed disabled:opacity-50",
      label: "text-center text-base font-normal text-[#1c1915]",
    },
    withIcon: {
      base: "static end-auto top-auto inline-flex translate-y-0 items-center justify-center rounded-none border border-[#1c1915] bg-transparent p-2 text-[#1c1915] hover:bg-[#efeae1] focus:ring-2 focus:ring-[#1c1915]/30 disabled:cursor-not-allowed disabled:opacity-50",
      icon: {
        defaultIcon: "h-4 w-4",
        successIcon: "h-4 w-4 text-[#1c1915]",
      },
    },
    withIconText: {
      base: "static end-auto top-auto inline-flex translate-y-0 items-center justify-center rounded-none border border-[#1c1915] bg-transparent px-[0.8rem] py-[0.4rem] font-[inherit] text-[#1c1915] hover:bg-[#efeae1] focus:ring-2 focus:ring-[#1c1915]/30 disabled:cursor-not-allowed disabled:opacity-50",
      icon: {
        defaultIcon: "me-1.5 h-4 w-4",
        successIcon: "me-1.5 h-4 w-4 text-[#1c1915]",
      },
      label: {
        base: "inline-flex items-center",
        defaultText: "text-base font-normal",
        successText: "text-base font-normal text-[#1c1915]",
      },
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
          md: "py-2.5 pr-10 pl-2.5 text-base",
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
          sm: "h-9 px-2 py-0 text-base",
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
    base: "rounded-none font-[inherit] text-base",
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
  drawer: {
    root: {
      base: "absolute z-40 h-full overflow-hidden border-r border-[#d7d0c4] bg-[#efeae1] p-0 text-[#1c1915] transition-transform",
      backdrop: "absolute inset-0 z-30 bg-[#1c1915]/20 md:hidden",
      position: {
        left: {
          on: "left-0 top-0 h-full w-72 transform-none",
          off: "left-0 top-0 h-full w-72 -translate-x-full",
        },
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
  sidebar: {
    root: {
      base: "h-full",
      collapsed: {
        on: "w-16",
        off: "w-full",
      },
      inner:
        "flex h-full min-h-0 flex-col overflow-hidden rounded-none bg-[#efeae1] px-3 py-3",
    },
    item: {
      base: "flex w-full items-center rounded-none p-2 text-left text-base font-normal text-[#1c1915] no-underline hover:bg-[#fffdf8]",
      active: "bg-[#fffdf8]",
      content: {
        base: "min-w-0 flex-1 truncate px-0",
      },
    },
    itemGroup: {
      base: "mt-0 space-y-1 border-0 pt-0",
    },
  },
  tabs: {
    base: "flex flex-col gap-4",
    tablist: {
      base: "flex text-center",
      variant: {
        default: "flex-wrap border-b border-[#d7d0c4]",
        underline: "-mb-px flex-wrap gap-x-6 border-b border-[#d7d0c4]",
        pills: "flex-wrap gap-2 text-base font-normal text-[#5c5348]",
        fullWidth:
          "grid w-full grid-flow-col divide-x divide-[#d7d0c4] rounded-none text-base font-normal",
      },
      tabitem: {
        base: "flex items-center justify-center rounded-none border-0 bg-transparent px-0 py-3 text-base font-normal shadow-none ring-0 first:ml-0 hover:bg-transparent focus:outline-none focus:ring-0 focus-visible:ring-0 disabled:cursor-not-allowed disabled:text-[#5c5348]/60",
        variant: {
          default: {
            base: "me-6 last:me-0",
            active: {
              on: "text-[#1c1915] underline underline-offset-4",
              off: "text-[#5c5348] hover:text-[#1c1915]",
            },
          },
          underline: {
            base: "-mb-px rounded-none border-b-2 border-transparent",
            active: {
              on: "rounded-none border-[#1c1915] text-[#1c1915]",
              off: "rounded-none text-[#5c5348] hover:border-[#c4bbae] hover:text-[#1c1915]",
            },
          },
          pills: {
            base: "",
            active: {
              on: "rounded-none border border-[#1c1915] bg-[#1c1915] text-[#f4f0e8]",
              off: "rounded-none border border-transparent hover:bg-[#efeae1] hover:text-[#1c1915]",
            },
          },
          fullWidth: {
            base: "ml-0 flex w-full rounded-none first:ml-0",
            active: {
              on: "rounded-none bg-[#efeae1] p-4 text-[#1c1915]",
              off: "rounded-none bg-transparent hover:bg-[#efeae1] hover:text-[#1c1915]",
            },
          },
        },
        icon: "me-2 h-5 w-5",
      },
    },
    tabitemcontainer: {
      base: "",
      variant: {
        default: "",
        underline: "",
        pills: "",
        fullWidth: "",
      },
    },
    tabpanel: "pt-2",
  },
  tooltip: {
    target: "inline-flex w-fit items-center",
    animation: "transition-opacity",
    arrow: {
      base: "absolute z-30 h-2.5 w-2.5 rotate-45 text-[0] leading-none",
      style: {
        dark: "bg-[#1c1915]",
        light: "border-b border-r border-[#c4bbae] bg-[#fffdf8]",
        auto: "border-b border-r border-[#c4bbae] bg-[#fffdf8]",
      },
      placement: "-6px",
    },
    base: "absolute z-10 inline-block max-w-[18rem] rounded-none px-2 py-1 text-sm font-normal shadow-none",
    hidden: "invisible opacity-0",
    style: {
      dark: "bg-[#1c1915] text-[#f4f0e8]",
      light: "border border-[#c4bbae] bg-[#fffdf8] text-[#1c1915]",
      auto: "border border-[#c4bbae] bg-[#fffdf8] text-[#1c1915]",
    },
    content: "relative z-20 leading-snug",
  },
});
