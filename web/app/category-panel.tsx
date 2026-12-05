"use client";

import Link from "next/link";
import { ChevronRight } from "@/components/icons";
import { cn } from "@/lib/cn";
import { categoryHref, type CategoryNode } from "./category-tree";
import styles from "./category-navigation.module.css";

/** The open mega menu; loaded on first use by CategoryNavigation. */
export default function CategoryPanel({ tree, activeDepartment, onActivate }: {
  tree: CategoryNode[];
  activeDepartment: CategoryNode;
  onActivate: (department: CategoryNode) => void;
}) {
  const setActiveDepartment = onActivate;
  return (
    <div className={styles.panel}>
            <div className={styles.departments}>
              <p className={styles.departmentsTitle}>Departamentet</p>
              <ul>
                {tree.map((department) => {
                  const current = department.name === activeDepartment.name;
                  return (
                    <li key={department.name}>
                      <Link
                        className={cn(styles.department, current ? styles.departmentCurrent : styles.departmentIdle)}
                        aria-current={current ? "true" : undefined}
                        href={categoryHref(department.name)}
                        onPointerEnter={(event) => {
                          if (event.pointerType !== "touch") setActiveDepartment(department);
                        }}
                        onFocus={() => setActiveDepartment(department)}
                      >
                        {department.name}
                        <ChevronRight className={styles.departmentArrow} aria-hidden="true" />
                      </Link>
                    </li>
                  );
                })}
              </ul>
            </div>
            <div className={styles.detail}>
              <div className={styles.detailHeader}>
                <h2 className={styles.detailTitle}>{activeDepartment.name}</h2>
                <Link className={styles.seeAll} href={categoryHref(activeDepartment.name)}>
                  Shiko të gjitha <ChevronRight className={styles.icon} aria-hidden="true" />
                </Link>
              </div>
              <div className={styles.categories}>
                {activeDepartment.children?.map((category) => {
                  const categoryPath = `${activeDepartment.name} > ${category.name}`;
                  return (
                    <section key={categoryPath}>
                      <h3 className={styles.categoryTitle}>
                        <Link className={styles.categoryLink} href={categoryHref(categoryPath)}>{category.name}</Link>
                      </h3>
                      {category.children && (
                        <ul className={styles.subcategories}>
                          {category.children.map((subcategory) => {
                            const subcategoryPath = `${categoryPath} > ${subcategory.name}`;
                            return (
                              <li key={subcategoryPath}>
                                <Link className={styles.subcategoryLink} href={categoryHref(subcategoryPath)}>{subcategory.name}</Link>
                              </li>
                            );
                          })}
                        </ul>
                      )}
                    </section>
                  );
                })}
              </div>
              <div className={styles.footerLinks}>
                <Link className={styles.footerLink} href="/search">Shfleto katalogun</Link>
                <Link className={styles.footerLink} href="/merchants">Lista e dyqaneve</Link>
                <Link className={styles.footerLink} href="/seller">Apliko si shitës</Link>
              </div>
            </div>
    </div>
  );
}
