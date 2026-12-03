import { WaInput, WaSwitch, WaTextarea } from "@awesome.me/webawesome/dist/react";
import { useCanvasItems } from "./App";
import React from "react";

export const PageSettings = () => {
  const { pageMetaData, setPageMetadata } = useCanvasItems();

  return (
    <div className="page-settings is-flex is-justify-content-space-between is-flex-direction-column">
      <div className="is-flex mb-3 mt-2">
        <WaSwitch
          checked={pageMetaData.active}
          onClick={(e) => setPageMetadata({ ...pageMetaData, active: e.target.checked })}
        >
          Enabled/Disabled
        </WaSwitch>
      </div>
      <div className="is-flex mb-3">
        <WaSwitch
          checked={pageMetaData.protected}
          onClick={(e) => setPageMetadata({ ...pageMetaData, protected: e.target.checked })}
        >
          Protected Page (requires login)
        </WaSwitch>
      </div>
      <div className="mb-3">
        <WaInput
          label="Page Url"
          id="pageUrl"
          value={pageMetaData.pageUrl}
          onInput={(e) => setPageMetadata({ ...pageMetaData, pageUrl: e.target.value })}
        />
      </div>
      <div className="mb-3">
        <WaInput
          label="Page Title"
          value={pageMetaData.title}
          onInput={(e) => setPageMetadata({ ...pageMetaData, title: e.target.value })}
        />
      </div>
      <div className="mb-3">
        <WaTextarea
          label="Page description"
          value={pageMetaData.description}
          onInput={(e) => setPageMetadata({ ...pageMetaData, description: e.target.value })}
        />
      </div>
    </div>
  );
};
