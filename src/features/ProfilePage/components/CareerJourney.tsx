'use client'

import { motion } from 'framer-motion'
import { Rocket } from 'lucide-react'
import { cn } from '@/shared/lib/Cn'
import { SectionHeading } from '@/shared/ui/SectionHeading'

const milestones = [
  {
    period: 'Dec 2020 — Apr 2021',
    title: 'Intern',
    description:
      'Came in as an intern with more curiosity than certainty. Learned a large internal product from the inside, shipped small but real things, and built the habit of understanding a system before changing it.',
    dot: 'bg-brand-orange',
    glow: 'shadow-brand-orange/45',
    highlight: false,
  },
  {
    period: 'Apr 2021 — Jul 2024',
    title: 'Middle Frontend Developer',
    description:
      'Grew from completing tasks to owning areas. Started spotting the patterns behind messy legacy code, improving the developer experience around it, and making changes other engineers could build on.',
    dot: 'bg-brand-pink',
    glow: 'shadow-brand-pink/45',
    highlight: false,
  },
  {
    period: 'Jul 2024 — Present',
    title: 'Senior Frontend Engineer',
    description:
      'Became the person trusted with ambiguous frontend work: shaping technical direction, reviewing hard trade-offs, mentoring teammates, and pushing the codebase toward simpler, healthier foundations.',
    dot: 'bg-brand-purple',
    glow: 'shadow-brand-purple/55',
    highlight: true,
  },
]

export function CareerJourney() {
  return (
    <section id="journey" className="py-12 md:py-16">
      <SectionHeading
        icon={Rocket}
        title="From Intern to Senior at Yandex Infrastructure"
        meta="Dec 2020 — Present"
      />

      <div className="rounded-3xl border border-border glass p-6 md:p-10">
        <div className="relative">
          {/* horizontal rail, desktop */}
          <div
            aria-hidden
            className="pointer-events-none absolute inset-x-0 top-2 hidden h-0.5 -translate-y-1/2 md:block"
          >
            <div className="absolute inset-0 rounded-full timeline-rail" />
            <motion.div
              initial={{ scaleX: 0 }}
              whileInView={{ scaleX: 1 }}
              viewport={{ once: true }}
              transition={{ duration: 1.2, ease: [0.22, 1, 0.36, 1] }}
              style={{ transformOrigin: 'left' }}
              className="absolute inset-0"
            >
              <div className="absolute inset-x-0 -inset-y-[3px] timeline-progress opacity-35 blur-[6px]" />
              <div className="absolute inset-0 rounded-full timeline-progress" />
            </motion.div>
          </div>

          {/* vertical rail, mobile */}
          <div
            aria-hidden
            className="pointer-events-none absolute bottom-0 left-1 top-2 w-0.5 rounded-full timeline-rail-vertical md:hidden"
          />

          <ol className="grid gap-8 md:grid-cols-3 md:gap-6">
            {milestones.map((m, i) => (
              <motion.li
                key={m.title}
                initial={{ opacity: 0, y: 20 }}
                whileInView={{ opacity: 1, y: 0 }}
                viewport={{ once: true }}
                transition={{ duration: 0.5, delay: 0.25 + i * 0.25 }}
                className="group relative pl-7 md:pl-0 md:pt-8"
              >
                <span className="absolute left-0 top-2 flex size-2.5 -translate-y-1/2 transition-transform duration-300 group-hover:scale-125 md:-translate-x-1/2">
                  {m.highlight ? (
                    <span
                      className={cn(
                        'absolute inline-flex size-full animate-ping rounded-full opacity-60',
                        m.dot
                      )}
                    />
                  ) : null}
                  <span
                    className={cn(
                      'relative inline-flex size-full rounded-full shadow-[0_0_12px_2px]',
                      m.dot,
                      m.glow
                    )}
                  />
                </span>
                <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
                  {m.period}
                </p>
                <h3
                  className={`mt-1 text-lg font-semibold ${
                    m.highlight ? 'gradient-text' : ''
                  }`}
                >
                  {m.title}
                </h3>
                <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                  {m.description}
                </p>
              </motion.li>
            ))}
          </ol>
        </div>
      </div>
    </section>
  )
}
