import { provideHttpClient } from '@angular/common/http';
import { ApplicationConfig, ErrorHandler, provideBrowserGlobalErrorListeners } from '@angular/core';
import { provideIcons, provideStrata } from 'ngx-strata';
import { GlobalErrorHandler } from './core/services/global-error-handler';
import { APP_ICONS } from './shared/utils/icon.config';

export const appConfig: ApplicationConfig = {
  providers: [
    { provide: ErrorHandler, useExisting: GlobalErrorHandler },
    provideBrowserGlobalErrorListeners(),
    provideHttpClient(),
    provideStrata({
      includeBaseIcons: true,
      tooltipDelayMs: 400,
    }),
    provideIcons(APP_ICONS),
  ],
};
