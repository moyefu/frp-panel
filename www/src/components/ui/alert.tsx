import * as React from "react"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "cn"

const alertVariants = cva(
  "group/alert relative grid w-full gap-0.5 rounded-none border px-2.5 py-2 text-left text-xs has-data-[slot=alert-action]:relative has-data-[slot=alert-action]:pr-18 has-[>svg]:grid-cols-[auto_1fr] has-[>svg]:gap-x-2 *:[svg]:row-span-2 *:[svg]:translate-y-0 *:[svg]:text-current *:[svg:not([class*='size-'])]:size-4",
  {
    variants: {
      variant: {
        default: "bg-card text-card-foreground",
        destructive:
          "border-destructive/40 border-l-4 border-l-destructive bg-destructive/5 text-destructive *:data-[slot=alert-description]:text-destructive/90 *:[svg]:text-current",
        warning:
          "border-amber-500/45 border-l-4 border-l-amber-500 bg-amber-50/90 text-amber-950 *:data-[slot=alert-description]:text-amber-900/90 *:[svg]:text-amber-600 dark:bg-amber-950/35 dark:text-amber-100 dark:*:data-[slot=alert-description]:text-amber-200/90 dark:*:[svg]:text-amber-400",
        info:
          "border-blue-500/45 border-l-4 border-l-blue-500 bg-blue-50/90 text-blue-950 *:data-[slot=alert-description]:text-blue-900/90 *:[svg]:text-blue-600 dark:bg-blue-950/35 dark:text-blue-100 dark:*:data-[slot=alert-description]:text-blue-200/90 dark:*:[svg]:text-blue-400",
        success:
          "border-emerald-500/45 border-l-4 border-l-emerald-500 bg-emerald-50/90 text-emerald-950 *:data-[slot=alert-description]:text-emerald-900/90 *:[svg]:text-emerald-600 dark:bg-emerald-950/35 dark:text-emerald-100 dark:*:data-[slot=alert-description]:text-emerald-200/90 dark:*:[svg]:text-emerald-400",
      },
    },
    defaultVariants: {
      variant: "default",
    },
  }
)

function Alert({
  className,
  variant,
  ...props
}: React.ComponentProps<"div"> & VariantProps<typeof alertVariants>) {
  return (
    <div
      data-slot="alert"
      role="alert"
      className={cn(alertVariants({ variant }), className)}
      {...props}
    />
  )
}

function AlertTitle({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="alert-title"
      className={cn(
        "font-medium group-has-[>svg]/alert:col-start-2 [&_a]:underline [&_a]:underline-offset-3 [&_a]:hover:text-foreground",
        className
      )}
      {...props}
    />
  )
}

function AlertDescription({
  className,
  ...props
}: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="alert-description"
      className={cn(
        "text-xs/relaxed text-balance text-muted-foreground md:text-pretty [&_a]:underline [&_a]:underline-offset-3 [&_a]:hover:text-foreground [&_p:not(:last-child)]:mb-2",
        className
      )}
      {...props}
    />
  )
}

function AlertAction({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="alert-action"
      className={cn(
        "absolute top-[calc(--spacing(1.25))] right-[calc(--spacing(1.25))]",
        className
      )}
      {...props}
    />
  )
}

export { Alert, AlertTitle, AlertDescription, AlertAction }
