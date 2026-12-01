"use client";

import * as Accordion from "@radix-ui/react-accordion";
import Link from "next/link";
import { useState } from "react";
import { ChevronDown, Heart, Menu, PackageSearch, Store, UserRound } from "lucide-react";
import { Sheet } from "@/components/ui/sheet";
import { categoryHref, categoryTree } from "./category-tree";

export default function MobileMenu() {
  const [open, setOpen] = useState(false);
  const close = () => setOpen(false);

  return (
    <Sheet
      open={open}
      onOpenChange={setOpen}
      side="left"
      title="Menyja"
      trigger={
        <button
          type="button"
          className="-ml-2 grid size-11 place-items-center rounded-md text-ink-soft hover:bg-canvas hover:text-ink lg:hidden"
          aria-label="Hap menynë"
        >
          <Menu className="size-6" aria-hidden="true" />
        </button>
      }
    >
      <nav aria-label="Navigimi për celular" className="pb-6">
        <div className="grid grid-cols-2 gap-2 p-4">
          {[
            { href: "/account", label: "Llogaria", icon: UserRound },
            { href: "/account#te-ruajtura", label: "Të ruajturat", icon: Heart },
            { href: "/orders/track", label: "Gjurmo porosinë", icon: PackageSearch },
            { href: "/merchants", label: "Dyqanet", icon: Store },
          ].map(({ href, label, icon: Icon }) => (
            <Link
              key={href}
              href={href}
              onClick={close}
              className="flex items-center gap-2 rounded-md border border-line px-3 py-3 text-[14px] font-medium text-ink hover:bg-canvas"
            >
              <Icon className="size-[18px] text-brand-700" aria-hidden="true" />
              {label}
            </Link>
          ))}
        </div>
        <p className="px-4 pb-1 pt-2 text-[12px] font-semibold uppercase tracking-wide text-muted">Kategoritë</p>
        <Accordion.Root type="single" collapsible>
          {categoryTree.map((department) => (
            <Accordion.Item key={department.name} value={department.name} className="border-b border-line">
              <Accordion.Header>
                <Accordion.Trigger className="group flex w-full items-center justify-between px-4 py-3.5 text-left text-[15px] font-medium text-ink">
                  {department.name}
                  <ChevronDown className="size-4 text-muted transition-transform group-data-[state=open]:rotate-180" aria-hidden="true" />
                </Accordion.Trigger>
              </Accordion.Header>
              <Accordion.Content className="bg-canvas px-4 pb-3 pt-1">
                <Link
                  href={categoryHref(department.name)}
                  onClick={close}
                  className="block py-2 text-[14px] font-semibold text-brand-700"
                >
                  Të gjitha në {department.name}
                </Link>
                <ul>
                  {department.children?.map((category) => {
                    const path = `${department.name} > ${category.name}`;
                    return (
                      <li key={path}>
                        <Link href={categoryHref(path)} onClick={close} className="block py-2 text-[14px] text-ink-soft">
                          {category.name}
                        </Link>
                      </li>
                    );
                  })}
                </ul>
              </Accordion.Content>
            </Accordion.Item>
          ))}
        </Accordion.Root>
        <div className="space-y-1 p-4">
          <Link href="/search" onClick={close} className="block py-2 text-[14px] font-medium text-ink">Të gjitha produktet</Link>
          <Link href="/seller" onClick={close} className="block py-2 text-[14px] font-semibold text-brand-700">Shit në ShopClass</Link>
        </div>
      </nav>
    </Sheet>
  );
}
